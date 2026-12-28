"use client";

// /publicar (docs/diseno/5-publicar-lugar.png): la página toma el color
// elegido, el nombre grande se edita en el sitio y la vista previa cambia al
// instante. El borrador se crea en la primera acción que lo necesita (subir
// una foto, guardar o publicar) y luego se guarda solo.

import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useEffect, useState } from "react";

import { TITLE_FONT } from "@/components/plataforma/fonts";
import * as api from "@/lib/editor/api";
import { editorErrorText, missingFromError } from "@/lib/editor/errors";
import {
  DEFAULT_PHOTO_LIMIT,
  eventErrors,
  eventMissing,
  LIMITS,
  missingText,
  newEventForm,
  newPlaceForm,
  placeErrors,
  placeMissing,
  placeSuggestions,
} from "@/lib/editor/form";
import { eventPreview, placePreview } from "@/lib/editor/preview";
import { previewPath } from "@/lib/editor/slug";
import type { EventEditable, PlaceEditable } from "@/lib/editor/types";
import { photoActions, useEventEditor, usePlaceEditor, type SaveState } from "@/lib/editor/use-editor";
import { pageTheme } from "@/lib/plataforma/colors";
import type { CityCard, PlaceType } from "@/lib/plataforma/types";

import { EventEditorFields, PlaceEditorFields } from "./EditorFields";
import { BigNameField, ChoiceButtons, CONTROL, FieldError, FOCUS, inkStyle } from "./fields";
import { EventPreview, PlacePreview } from "./Preview";

const EVENT = "evento";

type Initial = { kind: "place"; item: PlaceEditable } | { kind: "event"; item: EventEditable } | null;

/**
 * Lee ?lugar= o ?evento= y carga el borrador para seguir donde iba. Cuando es
 * la misma pantalla la que crea el borrador y escribe la URL, no se vuelve a
 * cargar: así no se pierde lo que la persona escribió.
 */
export function PublishLoader(props: { cities: CityCard[]; placeTypes: PlaceType[] }) {
  const params = useSearchParams();
  const placeSlug = params.get("lugar");
  const eventSlug = params.get(EVENT);
  const urlKey = placeSlug ? `p:${placeSlug}` : eventSlug ? `e:${eventSlug}` : "new";
  // La URL que escribió la propia pantalla (al crear el borrador) y desde qué clave.
  const [adopted, setAdopted] = useState<{ from: string; to: string } | null>(null);
  const [round, setRound] = useState(0);
  const key = adopted && adopted.to === urlKey ? adopted.from : urlKey;
  const [loaded, setLoaded] = useState<{ key: string; initial: Initial; error: string | null } | null>(null);

  useEffect(() => {
    if (key === "new") return;
    let alive = true;
    const slug = key.slice(2);
    const load: Promise<Initial> = key.startsWith("p:")
      ? api.getPlace(slug).then((item) => ({ kind: "place", item }))
      : api.getEvent(slug).then((item) => ({ kind: "event", item }));
    load.then(
      (initial) => alive && setLoaded({ key, initial, error: null }),
      (err: unknown) => alive && setLoaded({ key, initial: null, error: editorErrorText(err) }),
    );
    return () => {
      alive = false;
    };
  }, [key]);

  const screenProps = {
    ...props,
    onDraftURL: (to: string) => setAdopted({ from: key, to }),
    onRestart: () => {
      setAdopted(null);
      setRound((n) => n + 1);
      window.history.replaceState(null, "", "/publicar");
    },
  };

  if (key === "new") return <PublishScreen key={`new#${round}`} {...screenProps} initial={null} />;
  if (!loaded || loaded.key !== key) {
    return <p className="m-0 px-5 py-10 text-lg">Cargando tu borrador…</p>;
  }
  if (loaded.error) {
    return (
      <div className="mx-auto flex max-w-xl flex-col gap-4 px-5 py-10">
        <p className="m-0 text-lg font-bold">{loaded.error}</p>
        <Link href="/publicar" className="text-lg underline underline-offset-4">
          Empezar una página nueva
        </Link>
      </div>
    );
  }
  return <PublishScreen key={`${key}#${round}`} {...screenProps} initial={loaded.initial} />;
}

function SaveStatus({ state, dirty, hasDraft }: { state: SaveState; dirty: boolean; hasDraft: boolean }) {
  if (!hasDraft) return <span>Aún no se ha guardado nada.</span>;
  if (state === "saving") return <span>Guardando…</span>;
  if (state === "error") return <span>No se pudo guardar.</span>;
  if (dirty) return <span>Cambios sin guardar</span>;
  return <span>Borrador guardado</span>;
}

export function PublishScreen({
  cities,
  placeTypes,
  initial,
  onDraftURL,
  onRestart,
}: {
  cities: CityCard[];
  placeTypes: PlaceType[];
  initial: Initial;
  /** Avisa la clave de la URL que esta pantalla va a escribir (para no recargarse). */
  onDraftURL: (key: string) => void;
  onRestart: () => void;
}) {
  const router = useRouter();
  const [now] = useState(() => new Date());
  const [citySlug, setCitySlug] = useState(
    initial?.item.city.slug ?? cities[0]?.slug ?? "",
  );
  const city = cities.find((c) => c.slug === citySlug) ?? initial?.item.city ?? cities[0];
  const cityName = city?.name ?? "";

  const firstType = placeTypes[0]?.slug ?? "";
  const [choice, setChoice] = useState<string>(
    initial?.kind === "event" ? EVENT : initial?.kind === "place" ? initial.item.type.slug : firstType,
  );
  const isEvent = choice === EVENT;

  const place = usePlaceEditor({
    initial: initial?.kind === "place" ? initial.item : null,
    initialForm: () => newPlaceForm(firstType),
    citySlug,
  });
  const event = useEventEditor({
    initial: initial?.kind === "event" ? initial.item : null,
    initialForm: () => newEventForm(new Date()),
    citySlug,
  });
  const active = isEvent ? event : place;
  const draft = place.editable ?? event.editable;
  const locked = draft !== null;

  const [showErrors, setShowErrors] = useState(false);
  const [message, setMessage] = useState<string | null>(null);
  const [missingServer, setMissingServer] = useState<string[] | null>(null);
  const [publishing, setPublishing] = useState(false);
  const [previewOpen, setPreviewOpen] = useState(false);

  // Lugares de la ciudad, para elegir dónde es el evento.
  const [places, setPlaces] = useState<{ key: string; list: { slug: string; name: string }[] } | null>(null);
  useEffect(() => {
    if (!isEvent || !citySlug || places?.key === citySlug) return;
    let alive = true;
    api.getCityPlaces(citySlug).then(
      (list) => alive && setPlaces({ key: citySlug, list: list.map((p) => ({ slug: p.slug, name: p.name })) }),
      () => alive && setPlaces({ key: citySlug, list: [] }),
    );
    return () => {
      alive = false;
    };
  }, [isEvent, citySlug, places?.key]);

  // Con el borrador creado, la dirección queda en la URL para poder volver.
  const draftSlug = draft?.slug;
  useEffect(() => {
    if (!draftSlug) return;
    const isPlace = place.editable !== null;
    const url = `/publicar?${isPlace ? "lugar" : EVENT}=${encodeURIComponent(draftSlug)}`;
    if (window.location.pathname + window.location.search === url) return;
    onDraftURL(`${isPlace ? "p" : "e"}:${draftSlug}`);
    window.history.replaceState(null, "", url);
  }, [draftSlug, place.editable, onDraftURL]);

  // Guardado automático cuando ya hay borrador.
  const { dirty, flush, setError } = active;
  const hasDraft = active.editable !== null;
  useEffect(() => {
    if (!hasDraft || !dirty) return;
    const t = setTimeout(() => {
      flush().catch((err: unknown) => setError(editorErrorText(err)));
    }, 1200);
    return () => clearTimeout(t);
  }, [hasDraft, dirty, flush, setError, active.form]);

  // --- Datos derivados ---
  const theme = pageTheme(active.form.color);
  const placeType = placeTypes.find((t) => t.slug === place.form.typeSlug) ?? placeTypes[0];
  const photos = active.editable?.photos ?? [];
  const limit = active.editable?.limits.photos ?? DEFAULT_PHOTO_LIMIT;
  const pErrors = placeErrors(place.form);
  const eErrors = eventErrors(event.form, { requireJoinUrl: showErrors });
  const errors = isEvent ? eErrors : pErrors;
  const visibleErrors = showErrors ? errors : pickTyped(errors);
  const missing = isEvent ? eventMissing(event.form, photos.length, now) : placeMissing(place.form, photos.length);
  const name = isEvent ? event.form.title : place.form.name;
  const path = active.editable?.publicPath ?? previewPath(citySlug, name);
  const typeLabel = isEvent ? "tu evento" : "tu lugar";

  function setName(v: string) {
    if (isEvent) event.setForm((f) => ({ ...f, title: v }));
    else place.setForm((f) => ({ ...f, name: v }));
  }

  /** Cambia entre un tipo de lugar y Evento. Antes del borrador se lleva lo escrito. */
  function choose(next: string) {
    if (next === choice) return;
    const toEvent = next === EVENT;
    if (toEvent && !isEvent) {
      event.setForm((f) => ({ ...f, title: place.form.name, color: place.form.color, description: place.form.description }));
    } else if (!toEvent && isEvent) {
      place.setForm((f) => ({
        ...f,
        typeSlug: next,
        name: event.form.title,
        color: event.form.color,
        description: event.form.description,
      }));
    } else {
      place.setForm((f) => ({ ...f, typeSlug: next }));
    }
    setChoice(next);
  }

  const photoProps = {
    photos,
    limit,
    actions: isEvent ? photoActions(event) : photoActions(place),
  };

  async function saveDraft() {
    setMessage(null);
    setShowErrors(true);
    if (Object.keys(errors).length > 0) return setMessage("Revisa los campos marcados.");
    try {
      await active.flush();
      setMessage("Listo. Tu borrador quedó guardado; puedes volver cuando quieras.");
    } catch (err) {
      setMessage(editorErrorText(err));
    }
  }

  async function publishNow() {
    setMessage(null);
    setMissingServer(null);
    setShowErrors(true);
    if (Object.keys(errors).length > 0) return setMessage("Revisa los campos marcados.");
    if (missing.length > 0) return setMessage("Todavía faltan datos para publicar.");
    setPublishing(true);
    try {
      const saved = await active.flush();
      if (isEvent) event.replace(await api.publish("event", saved.slug));
      else place.replace(await api.publish("place", saved.slug));
      router.push(`/panel/${isEvent ? "eventos" : "lugares"}/${encodeURIComponent(saved.slug)}?publicado=1`);
    } catch (err) {
      setMissingServer(missingFromError(err));
      setMessage(editorErrorText(err));
      setPublishing(false);
    }
  }

  const typeOptions = [
    ...placeTypes.map((t) => ({ value: t.slug, label: t.name, disabled: locked && (isEvent || !place.editable) })),
    { value: EVENT, label: "Evento", disabled: locked && !isEvent },
  ];
  const shownMissing = missingServer && missingServer.length > 0 ? missingServer : missing;
  const suggestions = isEvent ? [] : placeSuggestions(place.form);

  if (!city) {
    return (
      <div className="mx-auto max-w-xl px-5 py-12">
        <h1 className={`${TITLE_FONT} m-0 text-[34px] font-extrabold`}>Muy pronto</h1>
        <p className="mt-3 text-lg">Todavía no hay ciudades abiertas para publicar. Vuelve en unos días.</p>
      </div>
    );
  }

  const previewNode = isEvent ? (
    <EventPreview
      event={eventPreview(event.form, {
        city: { slug: city.slug, name: cityName },
        photos,
        place: event.form.placeSlug
          ? (places?.list.find((p) => p.slug === event.form.placeSlug) ?? event.editable?.place ?? null)
          : null,
        slug: event.editable?.slug,
        now,
      })}
      path={path}
      now={now}
      virtual={event.form.locationKind === "virtual"}
      joinUrl={event.form.joinUrl}
    />
  ) : placeType ? (
    <PlacePreview
      place={placePreview(place.form, {
        type: placeType,
        city: { slug: city.slug, name: cityName },
        photos,
        slug: place.editable?.slug,
      })}
      path={path}
    />
  ) : null;

  return (
    <div className="flex flex-1 flex-col transition-colors" style={{ backgroundColor: theme.bg, ...inkStyle(theme.text, theme.bg) }}>
      <div className="mx-auto grid w-full max-w-6xl flex-1 grid-cols-1 gap-10 px-5 pt-[26px] pb-28 lg:grid-cols-[minmax(0,560px)_minmax(0,1fr)] lg:gap-14 lg:pb-12">
        <form
          noValidate
          onSubmit={(e) => {
            e.preventDefault();
            void publishNow();
          }}
          className="flex min-w-0 flex-col gap-6"
          aria-labelledby="publicar-titulo"
        >
          <div className="flex flex-col gap-2">
            <h1 id="publicar-titulo" className="m-0 text-[17px] font-bold">
              {isEvent ? "Publica tu evento" : "Publica tu lugar"} en {cityName}
            </h1>
            {cities.length > 1 && !locked ? (
              <label className="flex flex-col gap-1.5 text-base">
                Ciudad
                <select value={citySlug} onChange={(e) => setCitySlug(e.target.value)} className={`${CONTROL} h-12`}>
                  {cities.map((c) => (
                    <option key={c.slug} value={c.slug}>
                      {c.name}
                    </option>
                  ))}
                </select>
              </label>
            ) : null}
          </div>

          <BigNameField
            label="Nombre"
            value={name}
            onChange={setName}
            placeholder={isEvent ? "Nombre del evento" : "Nombre de tu lugar"}
            max={isEvent ? LIMITS.title.max : LIMITS.name.max}
            error={visibleErrors.name ?? visibleErrors.title}
          />

          <div className="flex flex-col gap-2">
            <ChoiceButtons label="Qué vas a publicar" options={typeOptions} value={choice} onChange={choose} />
            {locked ? (
              <p className="m-0 text-[15px] opacity-90">
                Ya guardamos este borrador.{" "}
                <button
                  type="button"
                  onClick={onRestart}
                  className={`min-h-11 cursor-pointer underline underline-offset-4 ${FOCUS}`}
                >
                  Empezar otra página
                </button>
              </p>
            ) : null}
            <FieldError>{visibleErrors.type}</FieldError>
          </div>

          {isEvent ? (
            <EventEditorFields
              variant="publish"
              form={event.form}
              setForm={event.setForm}
              errors={visibleErrors}
              photos={photoProps}
              cityName={cityName}
              places={places?.key === citySlug ? places.list : null}
              now={now}
            />
          ) : (
            <PlaceEditorFields
              variant="publish"
              form={place.form}
              setForm={place.setForm}
              errors={visibleErrors}
              photos={photoProps}
            />
          )}

          <div className="flex flex-col gap-3 pt-2">
            {shownMissing.length > 0 ? (
              <div className="rounded-[14px] bg-white p-4 text-[#17231F]">
                <p className="m-0 text-base font-bold">Para publicar {typeLabel} te falta:</p>
                <ul className="mt-1.5 mb-0 flex list-disc flex-col gap-0.5 pl-5 text-base">
                  {shownMissing.map((m) => (
                    <li key={m}>{missingText(m, isEvent ? "event" : "place")}</li>
                  ))}
                </ul>
              </div>
            ) : null}
            {suggestions.length > 0 ? (
              <ul className="m-0 flex list-none flex-col gap-1 p-0 text-[15px] opacity-90">
                {suggestions.map((s) => (
                  <li key={s}>Sugerencia: {s}</li>
                ))}
              </ul>
            ) : null}
            {message ? (
              <p role="status" className="m-0 rounded-[14px] bg-white px-4 py-3 text-base font-bold text-[#17231F]">
                {message}
              </p>
            ) : null}
            {active.error && active.state === "error" ? (
              <p role="alert" className="m-0 rounded-[14px] bg-white px-4 py-3 text-base font-bold text-[#B02C23]">
                {active.error}
              </p>
            ) : null}
            <button
              type="submit"
              disabled={publishing}
              className={`min-h-[58px] cursor-pointer rounded-[14px] px-5 text-lg font-bold disabled:opacity-70 ${FOCUS}`}
              style={{ backgroundColor: theme.buttonBg, color: theme.buttonText }}
            >
              {publishing ? "Publicando…" : "Publicar gratis"}
            </button>
            <button
              type="button"
              onClick={() => void saveDraft()}
              className={`min-h-12 cursor-pointer rounded-[14px] border-2 border-current bg-transparent px-5 text-base font-bold ${FOCUS}`}
            >
              Guardar borrador
            </button>
            <p className="m-0 text-center text-[15px] opacity-90" aria-live="polite">
              <SaveStatus state={active.state} dirty={active.dirty} hasDraft={hasDraft} />
              {hasDraft ? (
                <>
                  {" · "}
                  <Link href="/panel" className="underline underline-offset-4">
                    Ir a tus lugares y eventos
                  </Link>
                </>
              ) : null}
            </p>
          </div>
        </form>

        {/* Vista previa: columna fija en pantallas anchas; en celular, pantalla completa con el botón. */}
        <aside
          aria-label="Vista previa"
          className={
            previewOpen
              ? "fixed inset-0 z-40 overflow-y-auto px-5 pt-4 pb-10 lg:static lg:z-auto lg:overflow-visible lg:p-0"
              : "hidden lg:block"
          }
          style={previewOpen ? { backgroundColor: theme.bg } : undefined}
        >
          <div className="flex flex-col gap-3 lg:sticky lg:top-6">
            <div className="flex items-center justify-between gap-3">
              <p className="m-0 text-[17px] font-bold">Vista previa</p>
              <button
                type="button"
                onClick={() => setPreviewOpen(false)}
                className={`min-h-11 cursor-pointer rounded-[14px] border-2 border-current px-4 text-base font-bold lg:hidden ${FOCUS}`}
              >
                Volver a editar
              </button>
            </div>
            {previewNode}
          </div>
        </aside>
      </div>

      {!previewOpen ? (
        <div className="fixed inset-x-0 bottom-0 z-30 flex justify-center px-5 pb-4 lg:hidden">
          <button
            type="button"
            onClick={() => setPreviewOpen(true)}
            className={`min-h-12 cursor-pointer rounded-full bg-[#17231F] px-6 text-base font-bold text-white shadow-[0_6px_18px_rgba(0,0,0,0.25)] ${FOCUS}`}
          >
            Vista previa
          </button>
        </div>
      ) : null}
    </div>
  );
}

/** Antes de intentar publicar solo se marcan los campos con algo mal escrito, no los vacíos. */
function pickTyped(errors: Partial<Record<string, string>>): Partial<Record<string, string>> {
  const out: Partial<Record<string, string>> = {};
  for (const [k, v] of Object.entries(errors)) {
    if (k !== "name" && k !== "title" && k !== "type") out[k] = v;
  }
  return out;
}
