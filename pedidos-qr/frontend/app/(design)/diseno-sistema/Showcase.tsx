"use client";

import { useState, type ReactNode } from "react";

import {
  Badge,
  Button,
  Card,
  ChoiceGroup,
  Dialog,
  EmptyState,
  Input,
  Notice,
  PageHeader,
  QuantityStepper,
  RowSwitch,
  Select,
  StatusBadge,
  Switch,
  Textarea,
  buttonClasses,
} from "@/components/ui";
import type { Theme } from "@/lib/catalog/types";
import { themeFontVariables } from "@/lib/fonts";
import { formatCOP } from "@/lib/money";
import presets from "@/lib/theme/presets.json";
import { themeStyle } from "@/lib/theme/style";

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="flex flex-col gap-4">
      <h2 className="text-sm font-semibold tracking-wide text-ui-muted uppercase">{title}</h2>
      {children}
    </section>
  );
}

function PanelSample() {
  const [open, setOpen] = useState(true);
  const [available, setAvailable] = useState(true);
  const [dialog, setDialog] = useState(false);
  const [prep, setPrep] = useState<"si" | "no">("si");
  const [price, setPrice] = useState("28000");
  const [pointActive, setPointActive] = useState(true);
  const [qty, setQty] = useState(2);

  return (
    <div className="ui-panel bg-ui-bg text-ui-text">
      <div className="mx-auto flex max-w-5xl flex-col gap-12 px-6 py-10">
        <PageHeader
          eyebrow="La Esquina · Panel"
          title="Sistema visual"
          description="Piezas base del panel y del cliente. Simple, sobrio y fácil de leer."
          back={{ href: "/", label: "Inicio" }}
          actions={
            <>
              <Button variant="secondary">Ver catálogo</Button>
              <Button>Agregar producto</Button>
            </>
          }
        />

        <Section title="Botones">
          <div className="flex flex-wrap items-center gap-3">
            <Button>Guardar cambios</Button>
            <Button variant="secondary">Descargar QR</Button>
            <Button variant="ghost">Cancelar</Button>
            <Button variant="danger">Cancelar pedido</Button>
            <Button loading>Guardando</Button>
            <Button disabled>No disponible</Button>
          </div>
          <div className="flex flex-wrap items-center gap-3">
            <Button size="lg">Crear mi local</Button>
            <Button size="xl">Confirmar pago · {formatCOP(6_200_000)}</Button>
          </div>
        </Section>

        <Section title="Estados del pedido">
          <div className="flex flex-wrap gap-2">
            <StatusBadge status="awaiting_payment" />
            <StatusBadge status="received" />
            <StatusBadge status="preparing" />
            <StatusBadge status="ready" />
            <StatusBadge status="delivered" />
            <StatusBadge status="cancelled" />
            <StatusBadge status="expired" />
            <Badge tone="alert">Verificar edad</Badge>
            <Badge tone="due">Pago tardío</Badge>
          </div>
        </Section>

        <Section title="Caja: tarjeta de pedido">
          <div className="grid gap-4 md:grid-cols-3">
            <Card as="article" highlight className="flex flex-col gap-4">
              <div className="flex items-start justify-between gap-3">
                <div>
                  <p className="text-4xl leading-none font-bold tracking-tight">Mesa 7</p>
                  <p className="mt-1 text-ui-muted tabular-nums">Pedido 12 · hace 3 min</p>
                </div>
                <StatusBadge status="awaiting_payment" />
              </div>
              <ul className="flex flex-col gap-2 border-t border-ui-border pt-3">
                <li>
                  <p className="font-semibold">2 × Pizza margarita</p>
                  <p className="text-sm text-ui-muted">Grande, borde de queso</p>
                </li>
                <li>
                  <p className="font-semibold">1 × Limonada de coco</p>
                  <p className="text-sm text-ui-muted">Nota: sin hielo</p>
                </li>
              </ul>
              <div className="flex items-baseline justify-between border-t border-ui-border pt-3">
                <span className="text-ui-muted">Total · paga en caja</span>
                <span className="text-xl font-bold tabular-nums">{formatCOP(6_200_000)}</span>
              </div>
              <Button size="xl" fullWidth>
                Confirmar pago · {formatCOP(6_200_000)}
              </Button>
            </Card>
            <Card as="article" className="flex flex-col gap-4">
              <div className="flex items-start justify-between gap-3">
                <div>
                  <p className="text-4xl leading-none font-bold tracking-tight">Barra</p>
                  <p className="mt-1 text-ui-muted tabular-nums">Pedido 13 · hace 8 min</p>
                </div>
                <StatusBadge status="preparing" />
              </div>
              <ul className="border-t border-ui-border pt-3">
                <li className="font-semibold">3 × Cerveza artesanal</li>
              </ul>
              <Badge tone="alert" className="self-start">
                Verificar edad
              </Badge>
              <Button size="xl" fullWidth className="mt-auto">
                Marcar listo
              </Button>
            </Card>
            <EmptyState
              title="Sin pedidos listos"
              description="Cuando marques un pedido como listo, aparece aquí."
            />
          </div>
        </Section>

        <Section title="Formularios">
          <Card padding="lg" className="grid gap-5 md:grid-cols-2">
            <Input label="Nombre del producto" defaultValue="Pizza margarita" />
            <Input
              label="Precio"
              prefix="$"
              inputMode="numeric"
              hint="En pesos, sin puntos"
              value={price}
              onChange={(e) => setPrice(e.target.value)}
              error={price.trim() === "" || price === "0" ? "Escribe un precio mayor a $0" : undefined}
            />
            <Input label="Impuesto" suffix="%" inputMode="decimal" defaultValue="8" optional />
            <Select label="Categoría" defaultValue="pizzas">
              <option value="pizzas">Pizzas</option>
              <option value="bebidas">Bebidas</option>
            </Select>
            <Textarea
              label="Descripción"
              optional
              className="md:col-span-2"
              defaultValue="Tomate, mozzarella y albahaca fresca."
            />
            <ChoiceGroup
              legend="¿Tu local prepara los pedidos?"
              name="prep"
              value={prep}
              onChange={setPrep}
              options={[
                { value: "si", label: "Sí, se preparan", hint: "Cocina o barra" },
                { value: "no", label: "No, se entregan", hint: "Tienda o vitrina" },
              ]}
              className="md:col-span-2"
            />
          </Card>
        </Section>

        <Section title="Interruptores">
          <Card padding="lg" className="flex flex-col gap-6">
            <Switch
              size="lg"
              label="Local abierto"
              description={open ? "Tus clientes pueden pedir." : "Nadie puede pedir hasta que abras."}
              stateLabels={["Abierto", "Cerrado"]}
              checked={open}
              onChange={setOpen}
            />
            <div className="border-t border-ui-border" />
            <Switch label="Disponible" checked={available} onChange={setAvailable} stateLabels={["Sí", "No"]} />
            <div className="border-t border-ui-border" />
            <div className="flex items-center justify-between gap-4">
              <span className="font-semibold">Mesa 7</span>
              <RowSwitch
                label="Mesa 7 activa"
                checked={pointActive}
                onChange={setPointActive}
                stateLabels={["Activo", "Pausado"]}
              />
            </div>
            <div className="border-t border-ui-border" />
            <div className="flex items-center justify-between gap-4">
              <span className="font-semibold">Pizza margarita</span>
              <QuantityStepper value={qty} onChange={setQty} itemName="Pizza margarita" announce />
            </div>
          </Card>
        </Section>

        <Section title="Avisos">
          <div className="flex flex-col gap-3">
            <Notice title="Aún no tienes QR">Crea tus mesas y descárgalos para imprimir.</Notice>
            <Notice tone="success" title="Cambios guardados" />
            <Notice
              tone="error"
              title="No pudimos guardar el producto"
              action={<Button variant="secondary">Reintentar</Button>}
            >
              Revisa tu conexión e intenta de nuevo.
            </Notice>
            <Notice tone="offline" title="Sin conexión. Los pedidos pueden no estar al día" />
          </div>
        </Section>

        <Section title="Vacíos y diálogos">
          <div className="grid gap-4 md:grid-cols-2">
            <EmptyState
              title="Aún no tienes productos"
              description="Agrégalos y tus clientes los verán al escanear el QR."
              action={<Button>Agregar producto</Button>}
            />
            <Card padding="lg" className="flex flex-col items-start gap-3">
              <p className="text-ui-muted">El diálogo es una hoja en el celular y se centra en pantallas grandes.</p>
              <Button variant="secondary" onClick={() => setDialog(true)}>
                Cancelar pedido 12
              </Button>
            </Card>
          </div>
          <Dialog
            open={dialog}
            onClose={() => setDialog(false)}
            title="¿Cancelar el pedido 12?"
            description="El cliente verá que el local canceló su pedido."
            footer={
              <>
                <Button variant="secondary" onClick={() => setDialog(false)}>
                  Volver
                </Button>
                <Button variant="danger" onClick={() => setDialog(false)}>
                  Cancelar pedido
                </Button>
              </>
            }
          >
            <Textarea label="Motivo" hint="El cliente lo verá en su seguimiento." optional />
          </Dialog>
        </Section>
      </div>
    </div>
  );
}

function ClientSample({ name, preset }: { name: string; preset: keyof typeof presets }) {
  const p = presets[preset];
  const theme = { preset, ...p } as Theme;
  const [tip, setTip] = useState<"0" | "5" | "10">("0");
  return (
    <div
      style={themeStyle(theme)}
      className={`${themeFontVariables} ui-cliente font-t-body w-full max-w-[360px] overflow-hidden rounded-[28px] border border-black/10 bg-ui-bg text-ui-text shadow-ui-float`}
    >
      <div className="flex flex-col gap-5 p-5">
        <header>
          <h3 className="font-ui-title text-2xl leading-tight font-bold">{name}</h3>
          <p className="mt-1 text-ui-muted">Mesa 7 · Preset {preset}</p>
        </header>
        <Card className="flex items-start justify-between gap-3">
          <div>
            <p className="font-semibold">Pizza margarita</p>
            <p className="text-sm text-ui-muted">Tomate, mozzarella y albahaca.</p>
          </div>
          <p className="font-semibold tabular-nums">{formatCOP(2_800_000)}</p>
        </Card>
        <Input label="Tu nombre" placeholder="Para llamarte cuando esté listo" autoComplete="given-name" />
        <ChoiceGroup
          legend="Propina"
          name={`tip-${preset}`}
          value={tip}
          onChange={setTip}
          options={[
            { value: "0", label: "Sin propina" },
            { value: "5", label: "5 %" },
            { value: "10", label: "10 %" },
          ]}
        />
        <Notice tone="error" title="Tu banco rechazó el pago">
          Intenta con otro medio.
        </Notice>
        <Button size="lg" fullWidth>
          Pedir y pagar en caja · {formatCOP(6_200_000)}
        </Button>
        <a href="#" className={buttonClasses({ variant: "ghost", fullWidth: true })}>
          Seguir viendo la carta
        </a>
      </div>
    </div>
  );
}

export function Showcase() {
  return (
    <main className="min-h-dvh">
      <PanelSample />
      <div className="ui-panel bg-ui-subtle text-ui-text">
        <div className="mx-auto max-w-5xl px-6 py-10">
          <PageHeader
            title="Cliente: las piezas toman la marca del local"
            description="Mismas piezas, con el tema de cada negocio (tokens --t-*). Aquí, tres presets."
          />
          <div className="flex flex-wrap justify-center gap-8">
            <ClientSample name="Pizzería Don Tomate" preset="horno" />
            <ClientSample name="Bar La Calle" preset="barra" />
            <ClientSample name="Café Origen" preset="grano" />
          </div>
        </div>
      </div>
    </main>
  );
}
