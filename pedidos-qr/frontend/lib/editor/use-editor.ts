"use client";

// Estado de edición de un lugar o un evento, compartido por /publicar y el
// panel lateral "Editar". Lo guardado es siempre lo último que respondió el
// servidor (`editable`); el formulario es lo que la persona ve. Guardar envía
// solo la diferencia, en orden (una petición a la vez).

import { useCallback, useEffect, useRef, useState } from "react";

import * as api from "./api";
import { EditorError } from "./errors";
import {
  eventFormFrom,
  eventPatch,
  eventTimesISO,
  isEmptyPatch,
  placeFormFrom,
  placePatch,
  type EventForm,
  type PlaceForm,
} from "./form";
import { hoursErrors, sameHours, toApiHours } from "./hours";
import type { EditableKind, EventEditable, PlaceEditable } from "./types";

export type SaveState = "idle" | "saving" | "saved" | "error";

type Spec<E, F> = {
  kind: EditableKind;
  formFrom: (e: E) => F;
  /** Crea el borrador. Lanza un Error con mensaje si faltan datos para crearlo. */
  create: (f: F) => Promise<E>;
  /** Envía lo que cambió; devuelve lo último del servidor o null si no había nada. */
  sync: (e: E, f: F) => Promise<E | null>;
  hasChanges: (e: E, f: F) => boolean;
};

export type Editor<E, F> = {
  kind: EditableKind;
  editable: E | null;
  form: F;
  setForm: (update: (prev: F) => F) => void;
  /** Hay cambios en el formulario que el servidor todavía no tiene. */
  dirty: boolean;
  state: SaveState;
  error: string | null;
  setError: (msg: string | null) => void;
  /** Crea el borrador si no existe y lo devuelve. */
  ensure: () => Promise<E>;
  /** Crea si hace falta y guarda todo lo pendiente. */
  flush: () => Promise<E>;
  /** Reemplaza lo guardado con una respuesta del servidor (fotos, publicar…). */
  replace: (e: E) => void;
  /** Vuelve el formulario a lo guardado. */
  reset: () => void;
};

function useEditor<E, F>(spec: Spec<E, F>, initial: E | null, initialForm: () => F): Editor<E, F> {
  const [editable, setEditable] = useState<E | null>(initial);
  const [form, setFormState] = useState<F>(() => (initial ? spec.formFrom(initial) : initialForm()));
  const [state, setState] = useState<SaveState>("idle");
  const [error, setError] = useState<string | null>(null);

  // Lo último, para las funciones asíncronas.
  const formRef = useRef(form);
  const editableRef = useRef(editable);
  const creating = useRef<Promise<E> | null>(null);
  const queue = useRef<Promise<unknown>>(Promise.resolve());
  const specRef = useRef(spec);
  useEffect(() => {
    formRef.current = form;
    editableRef.current = editable;
    specRef.current = spec;
  });

  const setForm = useCallback((update: (prev: F) => F) => {
    setFormState((prev) => {
      const next = update(prev);
      formRef.current = next;
      return next;
    });
  }, []);

  const replace = useCallback((e: E) => {
    editableRef.current = e;
    setEditable(e);
  }, []);

  const ensure = useCallback(async (): Promise<E> => {
    if (editableRef.current) return editableRef.current;
    if (!creating.current) {
      creating.current = specRef.current.create(formRef.current).then(
        (e) => {
          replace(e);
          return e;
        },
        (err: unknown) => {
          creating.current = null;
          throw err;
        },
      );
    }
    return creating.current;
  }, [replace]);

  const flush = useCallback((): Promise<E> => {
    const run = async () => {
      setState("saving");
      try {
        const e = await ensure();
        const next = await specRef.current.sync(e, formRef.current);
        const latest = next ?? e;
        if (next) replace(next);
        setState("saved");
        setError(null);
        return latest;
      } catch (err) {
        setState("error");
        throw err;
      }
    };
    const p = queue.current.then(run, run);
    queue.current = p.catch(() => undefined);
    return p;
  }, [ensure, replace]);

  const reset = useCallback(() => {
    const e = editableRef.current;
    if (e) setForm(() => specRef.current.formFrom(e));
  }, [setForm]);

  const dirty = editable ? spec.hasChanges(editable, form) : false;

  return { kind: spec.kind, editable, form, setForm, dirty, state, error, setError, ensure, flush, replace, reset };
}

// --- Lugar ---

export function usePlaceEditor(opts: {
  initial: PlaceEditable | null;
  initialForm: () => PlaceForm;
  citySlug: string;
}): Editor<PlaceEditable, PlaceForm> {
  const { citySlug } = opts;
  return useEditor<PlaceEditable, PlaceForm>(
    {
      kind: "place",
      formFrom: placeFormFrom,
      create: (f) => {
        if (f.name.trim().length < 2) return Promise.reject(new EditorError("Escribe el nombre de tu lugar primero."));
        if (!f.typeSlug) return Promise.reject(new EditorError("Elige qué tipo de lugar es."));
        return api.createPlace({ name: f.name.trim(), typeSlug: f.typeSlug, citySlug, color: f.color });
      },
      sync: async (e, f) => {
        let latest: PlaceEditable | null = null;
        const saved = placeFormFrom(e);
        const patch = placePatch(saved, f);
        if (!isEmptyPatch(patch)) latest = await api.patchPlace(e.slug, patch);
        if (!sameHours(saved.hours, f.hours) && hoursErrors(f.hours).size === 0) {
          latest = await api.putHours(e.slug, toApiHours(f.hours));
        }
        return latest;
      },
      hasChanges: (e, f) => {
        const saved = placeFormFrom(e);
        return !isEmptyPatch(placePatch(saved, f)) || !sameHours(saved.hours, f.hours);
      },
    },
    opts.initial,
    opts.initialForm,
  );
}

// --- Evento ---

export function useEventEditor(opts: {
  initial: EventEditable | null;
  initialForm: () => EventForm;
  citySlug: string;
}): Editor<EventEditable, EventForm> {
  const { citySlug } = opts;
  return useEditor<EventEditable, EventForm>(
    {
      kind: "event",
      formFrom: eventFormFrom,
      create: (f) => {
        if (f.title.trim().length < 2) return Promise.reject(new EditorError("Escribe el nombre de tu evento primero."));
        const times = eventTimesISO(f);
        if (!times) return Promise.reject(new EditorError("Revisa la fecha y la hora del evento."));
        // Se crea presencial: el enlace de un evento virtual viaja después,
        // junto con el cambio a virtual (la base exige el enlace en los virtuales).
        return api.createEvent({
          title: f.title.trim(),
          citySlug,
          ...times,
          timezone: f.timezone,
          locationKind: "in_person",
          color: f.color,
        });
      },
      sync: async (e, f) => {
        const patch = eventPatch(eventFormFrom(e), f);
        return isEmptyPatch(patch) ? null : api.patchEvent(e.slug, patch);
      },
      hasChanges: (e, f) => !isEmptyPatch(eventPatch(eventFormFrom(e), f)),
    },
    opts.initial,
    opts.initialForm,
  );
}

// --- Fotos ---

type WithPhotos = { slug: string; photos: { id: string; position: number }[] };

/**
 * Acciones de fotos de un lugar o evento. Subir la primera foto crea el
 * borrador si todavía no existe (contracts.md N2.6).
 */
export function photoActions<E extends WithPhotos, F>(editor: Editor<E, F>) {
  const kind = editor.kind;
  const refetch = async (slug: string) =>
    (kind === "place" ? await api.getPlace(slug) : await api.getEvent(slug)) as unknown as E;
  return {
    upload: async (file: File) => {
      const e = await editor.ensure();
      editor.replace((await api.uploadPhoto(kind, e.slug, file)) as unknown as E);
    },
    remove: async (id: string) => {
      const e = await editor.ensure();
      const res = await api.deletePhoto(kind, e.slug, id);
      editor.replace(res ? (res as unknown as E) : await refetch(e.slug));
    },
    makeMain: async (id: string) => {
      const e = await editor.ensure();
      const ids = [...e.photos].sort((a, b) => a.position - b.position).map((p) => p.id);
      const next = [id, ...ids.filter((x) => x !== id)];
      editor.replace((await api.orderPhotos(kind, e.slug, next)) as unknown as E);
    },
    setAlt: async (id: string, alt: string) => {
      const e = await editor.ensure();
      editor.replace((await api.setPhotoAlt(kind, e.slug, id, alt)) as unknown as E);
    },
  };
}
