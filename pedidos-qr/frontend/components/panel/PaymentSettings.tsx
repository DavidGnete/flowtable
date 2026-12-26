"use client";

import { useEffect, useId, useState, type FormEvent } from "react";

import {
  Badge,
  Button,
  buttonClasses,
  Card,
  ChoiceGroup,
  Dialog,
  Input,
  Notice,
  RowSwitch,
  Switch,
} from "@/components/ui";
import { imageURL } from "@/lib/images";
import {
  getPaymentMethods,
  getStore,
  savePaymentMethods,
  updateStore,
  uploadImage,
} from "@/lib/panel/api";
import { errorText } from "@/lib/panel/errors";
import { notifyStoreChanged } from "@/lib/panel/events";
import {
  accountNumberHint,
  accountNumberLabel,
  accountTypeLabel,
  accountTypesFor,
  displayAccountNumber,
  draftFromMethod,
  emptyMethodDraft,
  MAX_HOLDER,
  MAX_NOTE,
  MAX_PAYMENT_METHODS,
  methodTitle,
  providerLabel,
  providers,
  recentChangeLabel,
  replaceAt,
  toInputs,
  validateMethod,
  validationFieldError,
  withProvider,
  type MethodDraft,
  type MethodErrors,
} from "@/lib/panel/payment-methods";
import type { PaymentMethod, PaymentMethodInput, Store, StorePatch } from "@/lib/panel/types";
import { useResource } from "@/lib/panel/use-resource";

import { ConfirmDialog, type ConfirmRequest } from "./dialogs";
import { LoadError, Loading } from "./feedback";
import { PhotoIcon, PlusIcon } from "./icons";

const MAX_IMAGE_BYTES = 5 * 1024 * 1024;

type Editing = { index: number | null; draft: MethodDraft; enableTransfer: boolean };

/**
 * Ajustes → "Cómo te pagan" (contracts.md §6.3). Todo se aplica de inmediato:
 * los interruptores con PATCH /panel/store y cada cuenta con PUT
 * /panel/payment-methods (reemplaza la lista completa).
 */
export function PaymentSettings({
  slug,
  store,
  onStoreChange,
}: {
  slug: string;
  store: Store;
  onStoreChange: (s: Store) => void;
}) {
  const methods = useResource(`payment-methods:${slug}`, () => getPaymentMethods(slug));
  const [busy, setBusy] = useState<string | null>(null);
  const [msg, setMsg] = useState<{ tone: "error" | "success"; text: string } | null>(null);
  const [editing, setEditing] = useState<Editing | null>(null);
  const [confirm, setConfirm] = useState<ConfirmRequest | null>(null);
  const [now, setNow] = useState(() => Date.now());

  // El aviso "Cambiaste tus datos de pago hace 5 min" avanza solo.
  useEffect(() => {
    const t = setInterval(() => setNow(Date.now()), 60_000);
    return () => clearInterval(t);
  }, []);

  const list = methods.data?.methods ?? [];
  const active = list.filter((m) => m.isActive);
  const recent = recentChangeLabel(methods.data?.updatedAt ?? null, now);

  async function patch(p: StorePatch, key: string) {
    setBusy(key);
    setMsg(null);
    try {
      const saved = await updateStore(slug, p);
      onStoreChange(saved);
      notifyStoreChanged();
    } catch (err) {
      setMsg({ tone: "error", text: errorText(err) });
    } finally {
      setBusy(null);
    }
  }

  function toggleCounter(on: boolean) {
    if (!on && !store.acceptsTransfer) {
      return setMsg({ tone: "error", text: "Deja al menos una forma de pago activa: en caja o por transferencia." });
    }
    void patch({ acceptsCounter: on }, "counter");
  }

  function toggleTransfer(on: boolean) {
    if (!on && !store.acceptsCounter) {
      return setMsg({ tone: "error", text: "Deja al menos una forma de pago activa: en caja o por transferencia." });
    }
    if (on && list.length === 0) {
      setMsg(null);
      return setEditing({ index: null, draft: emptyMethodDraft(), enableTransfer: true });
    }
    if (on && active.length === 0) {
      return setMsg({ tone: "error", text: "Activa al menos una de tus cuentas para recibir transferencias." });
    }
    void patch({ acceptsTransfer: on }, "transfer");
  }

  /**
   * Guarda la lista completa. Si el servidor apaga la transferencia (no quedó
   * ninguna cuenta activa), trae el local de nuevo para que el interruptor diga la verdad.
   */
  async function saveList(next: PaymentMethodInput[], enableTransfer = false): Promise<void> {
    const saved = await savePaymentMethods(slug, next);
    methods.setData(() => saved);
    setNow(() => Date.now());
    const hasActive = saved.methods.some((m) => m.isActive);
    if (enableTransfer && hasActive && !store.acceptsTransfer) {
      onStoreChange(await updateStore(slug, { acceptsTransfer: true }));
      notifyStoreChanged();
    } else if (store.acceptsTransfer && !hasActive) {
      onStoreChange(await getStore(slug));
      notifyStoreChanged();
    }
  }

  async function quick(next: PaymentMethodInput[], key: string, done: string) {
    setBusy(key);
    setMsg(null);
    try {
      await saveList(next);
      setMsg({ tone: "success", text: done });
    } catch (err) {
      setMsg({ tone: "error", text: errorText(err) });
    } finally {
      setBusy(null);
    }
  }

  function toggleActive(i: number, on: boolean) {
    const inputs = toInputs(list);
    void quick(
      replaceAt(inputs, i, { ...inputs[i], isActive: on }),
      `active:${i}`,
      on ? "Activamos la cuenta." : "Pausamos la cuenta. Tus clientes ya no la ven.",
    );
  }

  function askRemove(i: number) {
    const m = list[i];
    setConfirm({
      title: `¿Quitar ${methodTitle(m)}?`,
      description:
        active.length === 1 && m.isActive && store.acceptsTransfer
          ? "Es tu única cuenta activa: dejarás de recibir transferencias hasta que agregues otra."
          : "Tus clientes dejarán de verla. Los pedidos anteriores no cambian.",
      confirmLabel: "Quitar cuenta",
      onConfirm: () =>
        void quick(
          toInputs(list).filter((_, j) => j !== i),
          `remove:${i}`,
          "Quitamos la cuenta.",
        ),
    });
  }

  return (
    <Card as="section" id="pagos" padding="lg" aria-labelledby="pay-title" className="scroll-mt-6 flex flex-col gap-8">
      <div>
        <h2 id="pay-title" className="font-ui-title text-xl font-bold">
          Cómo te pagan
        </h2>
        <p className="mt-1 text-ui-muted">Elige cómo pueden pagarte tus clientes. Puedes usar las dos.</p>
      </div>

      <Switch
        label="Pago en caja"
        description="Tu cliente pide y paga en la caja: efectivo, datáfono o como cobres hoy."
        checked={store.acceptsCounter}
        onChange={toggleCounter}
        disabled={busy !== null}
        stateLabels={["Sí", "No"]}
      />

      <div className="flex flex-col gap-5">
        <Switch
          label="Transferencia"
          description="Tu cliente te transfiere a Bancolombia, Nequi o Nu y te avisa. Tú confirmas cuando veas el dinero en tu app del banco."
          checked={store.acceptsTransfer}
          onChange={toggleTransfer}
          disabled={busy !== null || (!methods.data && !methods.error)}
          stateLabels={["Sí", "No"]}
        />

        {recent && (
          <Notice tone="info" title={recent}>
            Si no fuiste tú, revisa que los números sean los tuyos antes de seguir cobrando.
          </Notice>
        )}

        {methods.error && !methods.data && <LoadError message={methods.error} onRetry={methods.reload} />}
        {!methods.data && !methods.error && <Loading text="Cargando tus cuentas…" />}

        {methods.data && (
          <div className="flex flex-col gap-3">
            <h3 className="font-semibold">Tus cuentas</h3>
            {list.length === 0 ? (
              <p className="rounded-ui-lg border border-dashed border-ui-border px-4 py-6 text-center text-ui-muted">
                Aún no tienes cuentas. Agrega la de Bancolombia, Nequi o Nu donde quieres recibir.
              </p>
            ) : (
              <ul className="flex flex-col gap-3">
                {list.map((m, i) => (
                  <MethodRow
                    key={m.id}
                    method={m}
                    busy={busy !== null}
                    onToggle={(on) => toggleActive(i, on)}
                    onEdit={() => setEditing({ index: i, draft: draftFromMethod(m), enableTransfer: false })}
                    onRemove={() => askRemove(i)}
                  />
                ))}
              </ul>
            )}
            {list.length < MAX_PAYMENT_METHODS ? (
              <Button
                variant="secondary"
                className="self-start"
                disabled={busy !== null}
                onClick={() => setEditing({ index: null, draft: emptyMethodDraft(), enableTransfer: false })}
              >
                <PlusIcon width={18} height={18} />
                Agregar cuenta
              </Button>
            ) : (
              <p className="text-sm text-ui-muted">Puedes tener hasta {MAX_PAYMENT_METHODS} cuentas.</p>
            )}
          </div>
        )}
      </div>

      <Switch
        label="Preparar antes de confirmar el pago"
        description={
          store.prepareBeforePayment
            ? "Útil si tus clientes pagan al final. En la caja verás “Preparar sin pago” y la cocina no tiene que esperar."
            : "Útil si tus clientes pagan al final. Hoy la cocina espera a que confirmes el pago."
        }
        checked={store.prepareBeforePayment}
        onChange={(v) => void patch({ prepareBeforePayment: v }, "prep")}
        disabled={busy !== null}
        stateLabels={["Sí", "No"]}
      />

      {msg && <Notice tone={msg.tone} title={msg.text} />}

      {active.length > 0 && <ClientPreview methods={active} />}

      {editing && (
        <MethodDialog
          key={`${editing.index ?? "new"}`}
          slug={slug}
          editing={editing}
          onClose={() => setEditing(null)}
          onSave={async (input) => {
            const next = replaceAt(toInputs(list), editing.index, input);
            await saveList(next, editing.enableTransfer);
            setEditing(null);
            setMsg({
              tone: "success",
              text: editing.enableTransfer ? "Listo. Ya recibes transferencias." : "Guardamos la cuenta.",
            });
          }}
          index={editing.index ?? list.length}
        />
      )}

      <ConfirmDialog request={confirm} onClose={() => setConfirm(null)} />
    </Card>
  );
}

function MethodRow({
  method: m,
  busy,
  onToggle,
  onEdit,
  onRemove,
}: {
  method: PaymentMethod;
  busy: boolean;
  onToggle: (on: boolean) => void;
  onEdit: () => void;
  onRemove: () => void;
}) {
  const qr = imageURL(m.qrImageKey);
  return (
    <li className="flex flex-col gap-3 rounded-ui-lg border border-ui-border p-4 sm:flex-row sm:items-start">
      <div className="flex min-w-0 flex-1 gap-3">
        {qr && (
          // eslint-disable-next-line @next/next/no-img-element -- imagen pública subida por el dueño
          <img src={qr} alt="" className="size-14 shrink-0 rounded-ui border border-ui-border bg-white object-contain" />
        )}
        <div className="min-w-0">
          <p className="font-semibold">{methodTitle(m)}</p>
          <p className="text-lg font-bold break-all tabular-nums">{displayAccountNumber(m.accountType, m.accountNumber)}</p>
          <p className="text-sm text-ui-muted">A nombre de {m.holderName}</p>
          {m.note && <p className="text-sm text-ui-muted italic">“{m.note}”</p>}
        </div>
      </div>
      <div className="flex flex-wrap items-center gap-1 sm:flex-col sm:items-end">
        <RowSwitch
          label={`${methodTitle(m)} activa`}
          checked={m.isActive}
          onChange={onToggle}
          stateLabels={["Activa", "Pausada"]}
          disabled={busy}
        />
        <div className="flex gap-1">
          <Button variant="ghost" onClick={onEdit} disabled={busy}>
            Editar
          </Button>
          <Button variant="ghost" className="text-ui-muted" onClick={onRemove} disabled={busy}>
            Quitar
          </Button>
        </div>
      </div>
    </li>
  );
}

function MethodDialog({
  slug,
  editing,
  index,
  onClose,
  onSave,
}: {
  slug: string;
  editing: Editing;
  index: number;
  onClose: () => void;
  onSave: (input: PaymentMethodInput) => Promise<void>;
}) {
  const [draft, setDraft] = useState<MethodDraft>(editing.draft);
  const [errors, setErrors] = useState<MethodErrors>({});
  const [formError, setFormError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [uploading, setUploading] = useState(false);
  const formId = useId();
  const set = (p: Partial<MethodDraft>) => setDraft((d) => ({ ...d, ...p }));
  const qr = imageURL(draft.qrImageKey);
  const types = accountTypesFor[draft.provider];

  async function onQR(file: File | undefined) {
    if (!file) return;
    setFormError(null);
    if (file.size > MAX_IMAGE_BYTES) return setFormError("La imagen pesa más de 5 MB. Usa una más liviana.");
    setUploading(true);
    try {
      set({ qrImageKey: await uploadImage(slug, file) });
    } catch (err) {
      setFormError(errorText(err));
    } finally {
      setUploading(false);
    }
  }

  async function submit(e: FormEvent) {
    e.preventDefault();
    const v = validateMethod(draft);
    if (!v.ok) {
      setErrors(v.errors);
      return;
    }
    setErrors({});
    setFormError(null);
    setBusy(true);
    try {
      await onSave(v.input);
    } catch (err) {
      const f = validationFieldError(err, index, draft.accountType);
      if (f) setErrors({ [f.field]: f.message });
      else setFormError(errorText(err));
      setBusy(false);
    }
  }

  return (
    <Dialog
      open
      onClose={() => {
        if (!busy) onClose();
      }}
      title={editing.index === null ? "Agregar cuenta" : "Editar cuenta"}
      description="Tus clientes verán estos datos para transferirte. Revísalos bien."
      footer={
        <>
          <Button variant="ghost" onClick={onClose} disabled={busy}>
            Volver
          </Button>
          <Button type="submit" form={formId} loading={busy} disabled={uploading}>
            Guardar cuenta
          </Button>
        </>
      }
    >
      <form id={formId} onSubmit={submit} className="flex flex-col gap-6" noValidate>
        <ChoiceGroup
          legend="Banco o app"
          name={`${formId}-provider`}
          options={providers}
          value={draft.provider}
          onChange={(p) => setDraft((d) => withProvider(d, p))}
        />
        <ChoiceGroup
          legend="Tipo"
          name={`${formId}-type`}
          options={types.map((t) => ({ value: t, label: accountTypeLabel[t] }))}
          value={draft.accountType}
          onChange={(t) => set({ accountType: t })}
          hint={errors.accountType}
        />
        <Input
          label={accountNumberLabel[draft.accountType]}
          hint={accountNumberHint[draft.accountType]}
          value={draft.accountNumber}
          onChange={(e) => set({ accountNumber: e.target.value })}
          inputMode={draft.accountType === "key" ? "text" : "numeric"}
          autoComplete="off"
          maxLength={70}
          error={errors.accountNumber}
        />
        <Input
          label="A nombre de"
          hint="Como aparece en tu cuenta. Así tu cliente sabe que es la correcta."
          value={draft.holderName}
          onChange={(e) => set({ holderName: e.target.value })}
          maxLength={MAX_HOLDER}
          error={errors.holderName}
        />

        <div className="flex flex-col gap-2">
          <p className="font-semibold">
            Código QR de tu cuenta <span className="font-normal text-ui-muted">(opcional)</span>
          </p>
          <p className="-mt-1 text-sm text-ui-muted">
            Una foto o captura del QR de tu app. Sirve si el cliente paga desde otro celular; lo principal es el número.
          </p>
          <div className="flex items-center gap-4">
            {qr ? (
              // eslint-disable-next-line @next/next/no-img-element -- imagen pública subida por el dueño
              <img src={qr} alt="QR de la cuenta" className="size-24 rounded-ui border border-ui-border bg-white object-contain" />
            ) : (
              <div
                aria-hidden
                className="grid size-24 place-items-center rounded-ui border border-dashed border-ui-field bg-ui-subtle text-ui-muted"
              >
                <PhotoIcon width={24} height={24} />
              </div>
            )}
            <div className="flex flex-col items-start gap-1">
              <label
                className={buttonClasses({
                  variant: "secondary",
                  className: "cursor-pointer has-focus-visible:outline-3 has-focus-visible:outline-ui-text",
                })}
              >
                {uploading ? "Subiendo…" : qr ? "Cambiar QR" : "Subir QR"}
                <input
                  type="file"
                  accept="image/jpeg,image/png,image/webp"
                  className="sr-only"
                  disabled={uploading || busy}
                  onChange={(e) => {
                    void onQR(e.target.files?.[0]);
                    e.target.value = "";
                  }}
                />
              </label>
              {qr && (
                <Button variant="ghost" className="text-ui-muted" onClick={() => set({ qrImageKey: null })}>
                  Quitar QR
                </Button>
              )}
            </div>
          </div>
        </div>

        <Input
          label="Nota para tu cliente"
          optional
          hint="Una instrucción corta."
          placeholder="Ejemplo: escribe tu número de pedido"
          value={draft.note}
          onChange={(e) => set({ note: e.target.value })}
          maxLength={MAX_NOTE}
          error={errors.note}
        />

        {formError && <Notice tone="error" title={formError} />}
      </form>
    </Dialog>
  );
}

/** Ejemplo de lo que ve el cliente en su seguimiento al pagar por transferencia. */
function ClientPreview({ methods }: { methods: PaymentMethod[] }) {
  return (
    <div className="flex flex-col gap-3 border-t border-ui-border pt-6">
      <div>
        <h3 className="font-semibold">Así lo verá tu cliente</h3>
        <p className="text-sm text-ui-muted">Un ejemplo con un pedido de $45.000.</p>
      </div>
      <div
        aria-label="Vista previa para el cliente"
        className="mx-auto flex w-full max-w-sm flex-col gap-4 rounded-[1.75rem] border-8 border-ui-text/90 bg-ui-bg p-4"
      >
        <div>
          <p className="text-sm text-ui-muted">Pedido 23</p>
          <p className="font-ui-title text-2xl font-bold tabular-nums">Transfiere $45.000</p>
          <p className="mt-1 text-sm">
            En la descripción escribe: <strong>Pedido 23</strong>
          </p>
        </div>
        {methods.map((m) => {
          const qr = imageURL(m.qrImageKey);
          return (
            <div key={m.id} className="flex flex-col gap-1 rounded-ui-lg border border-ui-border bg-ui-surface p-3">
              <div className="flex items-center justify-between gap-2">
                <p className="font-semibold">{providerLabel[m.provider]}</p>
                <Badge>{accountTypeLabel[m.accountType]}</Badge>
              </div>
              <p className="text-lg font-bold break-all tabular-nums">
                {displayAccountNumber(m.accountType, m.accountNumber)}
                <span aria-hidden className="ml-2 align-middle text-sm font-semibold text-ui-muted underline">
                  Copiar
                </span>
              </p>
              <p className="text-sm text-ui-muted">A nombre de {m.holderName}</p>
              {m.note && <p className="text-sm italic">{m.note}</p>}
              {qr && (
                // eslint-disable-next-line @next/next/no-img-element -- imagen pública subida por el dueño
                <img src={qr} alt="" className="mt-1 size-24 self-center rounded-ui bg-white object-contain" />
              )}
            </div>
          );
        })}
        <p className="text-center text-sm text-ui-muted">Abre tu app, paga y vuelve aquí.</p>
        <span className={buttonClasses({ fullWidth: true, className: "pointer-events-none" })} aria-hidden>
          Ya pagué
        </span>
      </div>
    </div>
  );
}
