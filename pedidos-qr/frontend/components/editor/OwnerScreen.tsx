"use client";

// Panel del dueño de un lugar o un evento (/panel/lugares/{slug} y
// /panel/eventos/{slug}). Estructura inspirada en el panel de Luma: resumen
// con la tarjeta de vista previa a la izquierda y "Horario y dirección" o
// "Cuándo y dónde" a la derecha, botones de acciones y el panel lateral
// "Editar" con los mismos campos de /publicar. Colores y letra de
// docs/diseno/6-panel-dueno.png; el bloque de premium no se construye.

import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useEffect, useState, type ReactNode } from "react";

import { PlacePhoto } from "@/components/plataforma/basics";
import { TITLE_FONT } from "@/components/plataforma/fonts";
import * as api from "@/lib/editor/api";
import { gmtOffset } from "@/lib/editor/datetime";
import { editorErrorText, missingFromError } from "@/lib/editor/errors";
import {
  eventErrors,
  eventFormFrom,
  eventMissing,
  missingText,
  placeErrors,
  placeFormFrom,
  placeMissing,
  placeSuggestions,
  type EventForm,
  type PlaceForm,
} from "@/lib/editor/form";
import { eventPreview, placePreview, statusColors, statusLabel } from "@/lib/editor/preview";
import type { EditableKind, EditableStatus, EventEditable, PlaceEditable } from "@/lib/editor/types";
import { photoActions, useEventEditor, usePlaceEditor, type Editor } from "@/lib/editor/use-editor";
import { joinUrlDomain } from "@/lib/editor/virtual";
import { copyText } from "@/lib/orders/clipboard";
import { pageTheme } from "@/lib/plataforma/colors";
import { calendarTile, formatEventSchedule, groupHours, timeZoneLabel } from "@/lib/plataforma/time";
import type { Photo, PlaceType } from "@/lib/plataforma/types";

import { EventEditorFields, PlaceEditorFields } from "./EditorFields";
import { EditSheet } from "./EditSheet";
import { FOCUS } from "./fields";

type Loaded = { kind: "place"; item: PlaceEditable } | { kind: "event"; item: EventEditable };

/** Carga el lugar o el evento de la persona y muestra su panel. */
export function OwnerScreen({ kind, slug }: { kind: EditableKind; slug: string }) {
  const key = `${kind}:${slug}`;
  const [state, setState] = useState<{ key: string; data: Loaded | null; error: string | null } | null>(null);

  useEffect(() => {
    let alive = true;
    const load: Promise<Loaded> =
      kind === "place"
        ? api.getPlace(slug).then((item) => ({ kind: "place", item }))
        : api.getEvent(slug).then((item) => ({ kind: "event", item }));
    load.then(
      (data) => alive && setState({ key, data, error: null }),
      (err: unknown) => alive && setState({ key, data: null, error: editorErrorText(err) }),
    );
    return () => {
      alive = false;
    };
  }, [key, kind, slug]);

  if (!state || state.key !== key) return <p className="m-0 px-5 py-10 text-lg">Cargando…</p>;
  if (state.error || !state.data) {
    return (
      <div className="mx-auto flex max-w-xl flex-col gap-4 px-5 py-12">
        <h1 className={`${TITLE_FONT} m-0 text-[32px] font-extrabold`}>No pudimos abrir esta página</h1>
        <p className="m-0 text-lg">{state.error}</p>
        <Link href="/panel" className="text-lg font-bold underline underline-offset-4">
          Volver a tus lugares y eventos
        </Link>
      </div>
    );
  }
  return state.data.kind === "place" ? (
    <PlaceOwner key={key} initial={state.data.item} />
  ) : (
    <EventOwner key={key} initial={state.data.item} />
  );
}

// --- Lugar ---

function PlaceOwner({ initial }: { initial: PlaceEditable }) {
  const editor = usePlaceEditor({ initial, initialForm: () => placeFormFrom(initial), citySlug: initial.city.slug });
  const item = editor.editable ?? initial;
  const [placeTypes, setPlaceTypes] = useState<PlaceType[] | null>(null);

  useEffect(() => {
    let alive = true;
    api.getPublicCity(item.city.slug).then(
      (r) => alive && r && r.placeTypes.length > 0 && setPlaceTypes(r.placeTypes),
      () => undefined,
    );
    return () => {
      alive = false;
    };
  }, [item.city.slug]);

  const form = editor.form;
  const type = placeTypes?.find((t) => t.slug === form.typeSlug) ?? item.type;
  const preview = placePreview(form, { type, city: item.city, photos: item.photos, slug: item.slug });
  const missing = placeMissing(placeFormFrom(item), item.photos.length);

  return (
    <OwnerLayout
      editor={editor}
      item={item}
      title={item.name}
      subtitle={`${item.type.name} en ${item.city.name}`}
      liveTitle={preview.name}
      liveSubtitle={`${type.name} en ${item.city.name}`}
      livePhoto={preview.photos[0] ?? null}
      liveColor={form.color}
      liveSummary={preview.summary}
      missing={missing}
      errors={placeErrors(form)}
      suggestions={placeSuggestions(form)}
      sheetTitle="Editar lugar"
      detailsTitle="Horario y dirección"
      details={<PlaceDetails form={form} cityName={item.city.name} />}
      fields={(errors) => (
        <PlaceEditorFields
          variant="sheet"
          form={form}
          setForm={editor.setForm}
          errors={errors}
          photos={{ photos: item.photos, limit: item.limits.photos, actions: photoActions(editor) }}
          placeTypes={placeTypes ?? [item.type]}
        />
      )}
    />
  );
}

function MapsLink({ address, city }: { address: string; city: string }) {
  const href = `https://www.google.com/maps/search/?api=1&query=${encodeURIComponent(`${address}, ${city}`)}`;
  return (
    <a
      href={href}
      target="_blank"
      rel="noopener noreferrer"
      className="inline-flex min-h-11 items-center self-start text-base font-bold text-[#0B5D4B] underline underline-offset-4"
    >
      Abrir en Google Maps
    </a>
  );
}

function PlaceDetails({ form, cityName }: { form: PlaceForm; cityName: string }) {
  const hours = groupHours(
    form.hours.map((d) => ({
      weekday: d.weekday,
      ranges: d.mode === "closed" ? [] : d.mode === "allDay" ? [{ opens: "00:00", closes: "23:59" }] : d.ranges,
    })),
  );
  const hasHours = form.hours.some((d) => d.mode !== "closed");
  return (
    <div className="flex flex-col gap-5">
      {hasHours ? (
        <dl className="m-0 grid grid-cols-[minmax(0,1fr)_auto] gap-x-4 gap-y-2 text-[17px]">
          {hours.map((g) => (
            <div key={g.label} className="contents">
              <dt>{g.label}</dt>
              <dd className="m-0 text-right font-bold">{g.value}</dd>
            </div>
          ))}
        </dl>
      ) : (
        <p className="m-0 text-[17px] text-[#44534D]">Todavía no tienes horario.</p>
      )}
      <div className="flex items-start gap-3">
        <PinIcon />
        <div className="flex min-w-0 flex-col">
          {form.address.trim() ? (
            <span className="text-[17px] break-words">{form.address}</span>
          ) : (
            <span className="text-[17px] text-[#44534D]">Sin dirección todavía.</span>
          )}
          {form.address.trim() ? <MapsLink address={form.address} city={cityName} /> : null}
        </div>
      </div>
    </div>
  );
}

// --- Evento ---

function EventOwner({ initial }: { initial: EventEditable }) {
  const editor = useEventEditor({ initial, initialForm: () => eventFormFrom(initial), citySlug: initial.city.slug });
  const item = editor.editable ?? initial;
  const [now] = useState(() => new Date());
  const [places, setPlaces] = useState<{ slug: string; name: string }[] | null>(null);

  useEffect(() => {
    let alive = true;
    api.getCityPlaces(item.city.slug).then(
      (list) => alive && setPlaces(list.map((p) => ({ slug: p.slug, name: p.name }))),
      () => alive && setPlaces([]),
    );
    return () => {
      alive = false;
    };
  }, [item.city.slug]);

  const form = editor.form;
  const placeRef = form.placeSlug
    ? (places?.find((p) => p.slug === form.placeSlug) ?? (item.place?.slug === form.placeSlug ? item.place : null))
    : null;
  const preview = eventPreview(form, { city: item.city, photos: item.photos, place: placeRef, slug: item.slug, now });
  const missing = eventMissing(eventFormFrom(item), item.photos.length, now);
  const schedule = formatEventSchedule(preview.startsAt, preview.endsAt, preview.timezone, now);

  return (
    <OwnerLayout
      editor={editor}
      item={item}
      title={item.title}
      subtitle={`Evento en ${item.city.name}`}
      liveTitle={preview.title}
      liveSubtitle={`${schedule.date}, ${schedule.time}`}
      livePhoto={preview.photos[0] ?? null}
      liveColor={form.color}
      liveSummary={form.locationKind === "virtual" ? "Evento virtual" : (placeRef?.name ?? preview.venueName)}
      missing={missing}
      errors={eventErrors(form)}
      sheetTitle="Editar evento"
      detailsTitle="Cuándo y dónde"
      details={<EventDetails form={form} startsAt={preview.startsAt} endsAt={preview.endsAt} now={now} place={placeRef} />}
      ended={item.ended}
      fields={(errors) => (
        <EventEditorFields
          variant="sheet"
          form={form}
          setForm={editor.setForm}
          errors={errors}
          photos={{ photos: item.photos, limit: item.limits.photos, actions: photoActions(editor) }}
          cityName={item.city.name}
          places={places}
          now={now}
        />
      )}
    />
  );
}

function EventDetails({
  form,
  startsAt,
  endsAt,
  now,
  place,
}: {
  form: EventForm;
  startsAt: string;
  endsAt: string;
  now: Date;
  place: { slug: string; name: string } | null;
}) {
  const schedule = formatEventSchedule(startsAt, endsAt, form.timezone, now);
  const tile = calendarTile(startsAt, form.timezone);
  const domain = form.locationKind === "virtual" ? joinUrlDomain(form.joinUrl) : null;
  return (
    <div className="flex flex-col gap-5">
      <div className="flex items-center gap-4">
        <div className="flex w-[58px] flex-none flex-col overflow-hidden rounded-[14px] border border-[#D9DEDA] bg-white text-center">
          <span className="bg-[#17231F] py-0.5 text-[15px] font-bold tracking-wide text-white uppercase">{tile.month}</span>
          <span className={`${TITLE_FONT} py-1 text-[26px] leading-none font-extrabold`}>{tile.day}</span>
        </div>
        <div className="flex flex-col">
          <span className={`${TITLE_FONT} text-[20px] leading-tight font-bold`}>{schedule.date}</span>
          <span className="text-[17px]">{schedule.time}</span>
          <span className="text-[15px] text-[#44534D]">
            {timeZoneLabel(startsAt, form.timezone)} ({gmtOffset(form.timezone, new Date(startsAt))})
          </span>
        </div>
      </div>
      <div className="flex items-start gap-3">
        <PinIcon />
        <div className="flex min-w-0 flex-col">
          {form.locationKind === "virtual" ? (
            <>
              <span className={`${TITLE_FONT} text-[20px] leading-tight font-bold`}>Evento virtual</span>
              {domain ? (
                <span className="text-[17px]">Se abre en {domain}</span>
              ) : (
                <span className="text-[17px] text-[#B02C23]">Falta el enlace del evento.</span>
              )}
            </>
          ) : (
            <>
              {place || form.venueName.trim() ? (
                <span className={`${TITLE_FONT} text-[20px] leading-tight font-bold`}>
                  {place?.name ?? form.venueName}
                </span>
              ) : null}
              {form.address.trim() ? (
                <span className="text-[17px] break-words">{form.address}</span>
              ) : !place ? (
                <span className="text-[17px] text-[#44534D]">Sin dirección todavía.</span>
              ) : null}
            </>
          )}
        </div>
      </div>
      {form.hostName.trim() ? (
        <p className="m-0 text-[17px]">
          Organiza <strong>{form.hostName}</strong>
        </p>
      ) : null}
    </div>
  );
}

// --- Común ---

function PinIcon() {
  return (
    <span
      aria-hidden="true"
      className="flex size-[58px] flex-none items-center justify-center rounded-[14px] border border-[#D9DEDA] bg-white"
    >
      <svg viewBox="0 0 24 24" width="26" height="26" fill="#0B5D4B">
        <path d="M12 22s-7-7.2-7-12.2A7 7 0 0 1 19 9.8C19 14.8 12 22 12 22Z" />
        <circle cx="12" cy="9.8" r="2.6" fill="#FFFFFF" />
      </svg>
    </span>
  );
}

function StatusBadge({ status }: { status: EditableStatus }) {
  // Sobre el color de la página: fondo blanco y el color del estado en la letra.
  const c = { bg: "#FFFFFF", text: status === "draft" ? "#17231F" : statusColors(status).bg };
  return (
    <span
      className="inline-flex items-center rounded-full px-3 py-0.5 text-[15px] font-bold"
      style={{ backgroundColor: c.bg, color: c.text }}
    >
      {statusLabel(status)}
    </span>
  );
}

const ACTION =
  "inline-flex min-h-11 cursor-pointer items-center justify-center gap-2 rounded-[14px] px-4 text-base font-bold no-underline disabled:cursor-not-allowed disabled:opacity-60 " +
  FOCUS;

type Common = {
  slug: string;
  status: EditableStatus;
  moderationNote: string;
  publicPath: string;
  photos: { id: string }[];
};

function OwnerLayout<E extends Common, F>({
  editor,
  item,
  title,
  subtitle,
  liveTitle,
  liveSubtitle,
  livePhoto,
  liveColor,
  liveSummary,
  missing,
  errors,
  sheetTitle,
  detailsTitle,
  details,
  fields,
  ended = false,
  suggestions = [],
}: {
  editor: Editor<E, F>;
  item: E;
  title: string;
  subtitle: string;
  liveTitle: string;
  liveSubtitle: string;
  livePhoto: Photo | null;
  liveColor: string;
  liveSummary: string;
  missing: string[];
  errors: Partial<Record<string, string>>;
  sheetTitle: string;
  detailsTitle: string;
  details: ReactNode;
  fields: (errors: Partial<Record<string, string>>) => ReactNode;
  ended?: boolean;
  suggestions?: string[];
}) {
  const params = useSearchParams();
  const justPublished = params.get("publicado") === "1";
  const [editing, setEditing] = useState(() => params.get("editar") === "1");
  const [saving, setSaving] = useState(false);
  const [notice, setNotice] = useState<{ tone: "ok" | "error"; text: string } | null>(
    justPublished ? { tone: "ok", text: "¡Listo! Tu página ya está publicada." } : null,
  );
  const [sheetError, setSheetError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [showErrors, setShowErrors] = useState(false);

  const kind = editor.kind;
  const theme = pageTheme(liveColor);
  const published = item.status === "published";
  const suspended = item.status === "suspended";
  const visibleErrors = showErrors ? errors : {};

  function closeSheet() {
    editor.reset();
    setEditing(false);
    setSheetError(null);
    setShowErrors(false);
  }

  async function saveSheet() {
    setShowErrors(true);
    setSheetError(null);
    if (Object.keys(errors).length > 0) return setSheetError("Revisa los campos marcados.");
    setSaving(true);
    try {
      await editor.flush();
      setEditing(false);
      setShowErrors(false);
      setNotice({ tone: "ok", text: "Cambios guardados." });
    } catch (err) {
      setSheetError(editorErrorText(err));
    } finally {
      setSaving(false);
    }
  }

  async function togglePublish() {
    setNotice(null);
    if (!published && missing.length > 0) {
      setNotice({ tone: "error", text: "Todavía faltan datos para publicar. Toca Editar para completarlos." });
      return;
    }
    setBusy(true);
    try {
      const next = published ? await api.unpublish(kind, item.slug) : await api.publish(kind, item.slug);
      editor.replace(next as unknown as E);
      setNotice({
        tone: "ok",
        text: published ? "Tu página volvió a borrador: ya no se ve en público." : "¡Listo! Tu página ya está publicada.",
      });
    } catch (err) {
      const m = missingFromError(err);
      setNotice({
        tone: "error",
        text: m && m.length > 0 ? `Para publicar te falta: ${m.map((k) => missingText(k, kind)).join(", ").toLowerCase()}.` : editorErrorText(err),
      });
    } finally {
      setBusy(false);
    }
  }

  async function copyLink() {
    const ok = await copyText(`${window.location.origin}${item.publicPath}`);
    setNotice(
      ok
        ? { tone: "ok", text: published ? "Enlace copiado." : "Enlace copiado. Funcionará cuando publiques tu página." }
        : { tone: "error", text: "No pudimos copiar el enlace. Cópialo de la barra del navegador en tu página." },
    );
  }

  return (
    <div className="flex flex-1 flex-col">
      <header className="transition-colors" style={{ backgroundColor: theme.bg, color: theme.text }}>
        <div className="mx-auto flex w-full max-w-6xl flex-col gap-2 px-5 pt-4 pb-[22px]">
          <Link href="/panel" className="inline-flex min-h-11 items-center self-start text-base underline underline-offset-4">
            Tus lugares y eventos
          </Link>
          <div className="flex flex-wrap items-center gap-3">
            <h1 className={`${TITLE_FONT} m-0 text-[32px] leading-[1.05] font-extrabold break-words md:text-[40px]`}>{title}</h1>
            <StatusBadge status={item.status} />
          </div>
          <p className="m-0 text-[17px]">{subtitle}</p>
          <div className="mt-2 flex flex-wrap gap-2">
            {published ? (
              <a
                href={item.publicPath}
                target="_blank"
                rel="noopener noreferrer"
                className={`${ACTION} bg-white text-[#17231F]`}
              >
                Ver página
              </a>
            ) : (
              <span className={`${ACTION} cursor-default border-2 border-current opacity-80`} title="Publica para ver tu página">
                Ver página (sin publicar)
              </span>
            )}
            <button type="button" onClick={() => setEditing(true)} className={`${ACTION} bg-white text-[#17231F]`}>
              Editar
            </button>
            <button type="button" onClick={() => void copyLink()} className={`${ACTION} border-2 border-current`}>
              Copiar enlace
            </button>
            <button
              type="button"
              disabled={busy || suspended || (!published && ended)}
              onClick={() => void togglePublish()}
              className={`${ACTION}`}
              style={published ? { border: "2px solid currentColor" } : { backgroundColor: theme.buttonBg, color: theme.buttonText }}
            >
              {busy ? "Un momento…" : published ? "Despublicar" : "Publicar"}
            </button>
          </div>
        </div>
      </header>

      <main className="mx-auto grid w-full max-w-6xl flex-1 grid-cols-1 gap-8 px-5 pt-[26px] pb-12 md:grid-cols-[minmax(0,300px)_minmax(0,1fr)] lg:grid-cols-[minmax(0,340px)_minmax(0,1fr)] md:gap-10">
        <div className={notice || suspended || ended ? "flex flex-col gap-5 md:col-span-2" : "hidden"}>
          {notice ? (
            <p
              role="status"
              className={`m-0 rounded-[14px] px-4 py-3 text-[17px] font-bold ${
                notice.tone === "ok" ? "bg-[#E3EEE8] text-[#0B5D4B]" : "bg-[#FBE9E7] text-[#B02C23]"
              }`}
            >
              {notice.text}
            </p>
          ) : null}
          {suspended ? (
            <div className="rounded-[14px] border-2 border-[#B02C23] bg-white p-4">
              <p className="m-0 text-[17px] font-bold text-[#B02C23]">El equipo de la plataforma ocultó esta página.</p>
              {item.moderationNote ? <p className="mt-1 mb-0 text-[17px]">Motivo: {item.moderationNote}</p> : null}
              <p className="mt-1 mb-0 text-base text-[#44534D]">
                Puedes seguir editándola. Cuando el equipo la reactive, podrás publicarla de nuevo.
              </p>
            </div>
          ) : null}
          {ended ? (
            <p className="m-0 rounded-[14px] bg-[#17231F] px-4 py-3 text-[17px] font-bold text-white">
              Este evento ya pasó. Su página sigue abierta para quien tenga el enlace.
            </p>
          ) : null}
        </div>

        {/* Tarjeta de vista previa, en vivo mientras editas */}
        <section aria-label="Vista previa" className="flex flex-col gap-3">
          <div
            className="flex flex-col overflow-hidden rounded-[18px] shadow-[0_6px_24px_rgba(0,0,0,0.12)] transition-colors"
            style={{ backgroundColor: theme.bg, color: theme.text }}
          >
            {livePhoto ? (
              <PlacePhoto photo={livePhoto} fallback={theme.bg} className="aspect-square w-full" />
            ) : (
              <div className="flex aspect-square w-full items-center justify-center border-b-2 border-dashed border-current p-6 text-center text-[17px]">
                Sin foto todavía
              </div>
            )}
            <div className="flex flex-col gap-1 p-5">
              <p className={`${TITLE_FONT} m-0 text-[28px] leading-[1.05] font-extrabold break-words`}>{liveTitle}</p>
              <p className="m-0 text-[17px] font-bold">{liveSubtitle}</p>
              {liveSummary ? <p className="m-0 line-clamp-3 text-base">{liveSummary}</p> : null}
            </div>
          </div>
          <p className="m-0 text-[15px] break-all text-[#44534D]">{item.publicPath}</p>
        </section>

        <div className="flex flex-col gap-6">
          <section aria-labelledby="detalles" className="flex flex-col gap-4 rounded-[18px] border border-[#D9DEDA] bg-white p-5">
            <div className="flex items-center justify-between gap-3">
              <h2 id="detalles" className={`${TITLE_FONT} m-0 text-[24px] font-bold`}>
                {detailsTitle}
              </h2>
              <button
                type="button"
                onClick={() => setEditing(true)}
                className={`min-h-11 cursor-pointer rounded-[14px] px-2 text-base font-bold text-[#0B5D4B] underline underline-offset-4 ${FOCUS}`}
              >
                Editar
              </button>
            </div>
            {details}
          </section>

          {!published && missing.length > 0 ? (
            <section aria-labelledby="falta" className="flex flex-col gap-2 rounded-[18px] bg-[#FFF6D6] p-5">
              <h2 id="falta" className={`${TITLE_FONT} m-0 text-[22px] font-bold`}>
                Para publicar te falta
              </h2>
              <ul className="m-0 flex list-disc flex-col gap-1 pl-5 text-[17px]">
                {missing.map((m) => (
                  <li key={m}>{missingText(m, kind)}</li>
                ))}
              </ul>
              <button
                type="button"
                onClick={() => setEditing(true)}
                className={`${ACTION} mt-2 self-start bg-[#0B5D4B] text-white`}
              >
                Completar ahora
              </button>
            </section>
          ) : null}

          {suggestions.length > 0 ? (
            <section aria-labelledby="sugerencias" className="flex flex-col gap-2 rounded-[18px] bg-[#E3EEE8] p-5">
              <h2 id="sugerencias" className={`${TITLE_FONT} m-0 text-[22px] font-bold`}>
                Sugerencias
              </h2>
              <ul className="m-0 flex list-disc flex-col gap-1 pl-5 text-[17px]">
                {suggestions.map((s) => (
                  <li key={s}>{s}</li>
                ))}
              </ul>
            </section>
          ) : null}

          <p className="m-0 text-base text-[#44534D]">
            Las visitas y los mensajes de tu página llegan muy pronto a este panel.
          </p>
        </div>
      </main>

      <EditSheet
        open={editing}
        onClose={closeSheet}
        title={sheetTitle}
        footer={
          <div className="flex flex-col gap-2">
            {sheetError ? (
              <p role="alert" className="m-0 text-base font-bold text-[#B02C23]">
                {sheetError}
              </p>
            ) : null}
            <button
              type="button"
              disabled={saving}
              onClick={() => void saveSheet()}
              className={`min-h-[58px] w-full cursor-pointer rounded-[14px] bg-[#0B5D4B] px-5 text-lg font-bold text-white disabled:opacity-70 ${FOCUS}`}
            >
              {saving ? "Guardando…" : "Guardar cambios"}
            </button>
          </div>
        }
      >
        {fields(visibleErrors)}
      </EditSheet>
    </div>
  );
}
