"use client";

// Los campos de un lugar o un evento, en el orden de la imagen 5. Los mismos
// componentes sirven en /publicar (variant "publish", sobre el color de la
// página) y en el panel lateral "Editar" del panel del dueño (variant "sheet",
// con secciones: Diseño, Fotos, Descripción, Horario o Fecha, Ubicación y
// Organizador).

import type { ReactNode } from "react";

import { LIMITS, type EventForm, type FieldErrors, type PlaceForm } from "@/lib/editor/form";
import type { EditablePhoto } from "@/lib/editor/types";
import type { PlaceType } from "@/lib/plataforma/types";

import { EventLocationFields, EventTimeFields } from "./EventFields";
import { ChoiceButtons, ColorPicker, Section, TextArea, TextField } from "./fields";
import { HoursEditor } from "./HoursEditor";
import { PhotosEditor, type PhotoActions } from "./PhotosEditor";

type Variant = "publish" | "sheet";

function Group({ variant, title, id, children }: { variant: Variant; title: string; id: string; children: ReactNode }) {
  if (variant === "publish") return <>{children}</>;
  return (
    <Section title={title} id={id}>
      {children}
    </Section>
  );
}

type PhotosProps = { photos: EditablePhoto[]; limit: number; actions: PhotoActions };

export function PlaceEditorFields({
  variant,
  form,
  setForm,
  errors,
  photos,
  placeTypes,
}: {
  variant: Variant;
  form: PlaceForm;
  setForm: (update: (prev: PlaceForm) => PlaceForm) => void;
  errors: FieldErrors;
  photos: PhotosProps;
  /** Solo en el panel lateral: en /publicar el tipo se elige arriba. */
  placeTypes?: PlaceType[];
}) {
  return (
    <>
      {variant === "sheet" ? (
        <Section title="Nombre y tipo" id="ed-nombre">
          <TextField
            label="Nombre"
            value={form.name}
            maxLength={LIMITS.name.max}
            error={errors.name}
            onChange={(e) => setForm((f) => ({ ...f, name: e.target.value }))}
          />
          {placeTypes && placeTypes.length > 0 ? (
            <ChoiceButtons
              label="Tipo de lugar"
              options={placeTypes.map((t) => ({ value: t.slug, label: t.name }))}
              value={form.typeSlug}
              onChange={(typeSlug) => setForm((f) => ({ ...f, typeSlug }))}
            />
          ) : null}
        </Section>
      ) : null}
      <Group variant={variant} title="Diseño" id="ed-diseno">
        <ColorPicker value={form.color} onChange={(color) => setForm((f) => ({ ...f, color }))} />
      </Group>
      <Group variant={variant} title="Fotos" id="ed-fotos">
        <PhotosEditor photos={photos.photos} limit={photos.limit} actions={photos.actions} compact={variant === "sheet"} />
      </Group>
      <Group variant={variant} title="Descripción" id="ed-descripcion">
        <TextArea
          label="Cuéntale a la gente cómo es"
          placeholder="Qué ofreces, para quién es y qué lo hace distinto"
          value={form.description}
          max={LIMITS.placeDescription}
          error={errors.description}
          onChange={(e) => setForm((f) => ({ ...f, description: e.target.value }))}
        />
      </Group>
      <Group variant={variant} title="Horario (opcional)" id="ed-horario">
        <HoursEditor value={form.hours} onChange={(hours) => setForm((f) => ({ ...f, hours }))} compact={variant === "sheet"} />
      </Group>
      <Group variant={variant} title="Ubicación" id="ed-ubicacion">
        <TextField
          label="Dirección"
          optional
          placeholder="Calle, carrera y número, y el barrio"
          value={form.address}
          maxLength={LIMITS.address}
          autoComplete="street-address"
          hint="Con la dirección, la gente abre Google Maps para llegar."
          error={errors.address}
          onChange={(e) => setForm((f) => ({ ...f, address: e.target.value }))}
        />
      </Group>
    </>
  );
}

export function EventEditorFields({
  variant,
  form,
  setForm,
  errors,
  photos,
  cityName,
  places,
  now,
}: {
  variant: Variant;
  form: EventForm;
  setForm: (update: (prev: EventForm) => EventForm) => void;
  errors: FieldErrors;
  photos: PhotosProps;
  cityName: string;
  places: { slug: string; name: string }[] | null;
  now: Date;
}) {
  return (
    <>
      {variant === "sheet" ? (
        <Section title="Nombre" id="ed-nombre">
          <TextField
            label="Nombre del evento"
            value={form.title}
            maxLength={LIMITS.title.max}
            error={errors.title}
            onChange={(e) => setForm((f) => ({ ...f, title: e.target.value }))}
          />
        </Section>
      ) : null}
      <Group variant={variant} title="Diseño" id="ed-diseno">
        <ColorPicker value={form.color} onChange={(color) => setForm((f) => ({ ...f, color }))} />
      </Group>
      <Group variant={variant} title="Fotos" id="ed-fotos">
        <PhotosEditor photos={photos.photos} limit={photos.limit} actions={photos.actions} compact={variant === "sheet"} />
      </Group>
      <Group variant={variant} title="Descripción" id="ed-descripcion">
        <TextArea
          label="Cuéntale a la gente de qué se trata"
          placeholder="Qué va a pasar, para quién es y qué hay que llevar"
          value={form.description}
          max={LIMITS.eventDescription}
          error={errors.description}
          onChange={(e) => setForm((f) => ({ ...f, description: e.target.value }))}
        />
      </Group>
      <Group variant={variant} title="Fecha" id="ed-fecha">
        <EventTimeFields form={form} setForm={setForm} errors={errors} now={now} compact={variant === "sheet"} />
      </Group>
      <Group variant={variant} title="Ubicación" id="ed-ubicacion">
        <EventLocationFields
          form={form}
          setForm={setForm}
          errors={errors}
          cityName={cityName}
          places={places}
          compact={variant === "sheet"}
        />
      </Group>
      <Group variant={variant} title="Organizador" id="ed-organizador">
        <TextField
          label="Quién organiza"
          optional
          placeholder="Tu nombre, tu colectivo o tu marca"
          value={form.hostName}
          maxLength={LIMITS.hostName}
          error={errors.hostName}
          onChange={(e) => setForm((f) => ({ ...f, hostName: e.target.value }))}
        />
      </Group>
    </>
  );
}
