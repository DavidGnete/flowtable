// Formas JSON de la API de administración (contracts.md N2.5).

import type { CityRef, Photo } from "@/lib/plataforma/types";

export type AdminKind = "place" | "event";

export type AdminStatus = "draft" | "in_review" | "published" | "suspended";

export type AdminItem = {
  kind: AdminKind;
  id: string;
  slug: string;
  name: string;
  city: CityRef;
  status: AdminStatus;
  deleted: boolean;
  /** Motivo que escribió el admin al ocultarlo (vacío si no). */
  moderationNote?: string;
  ownerName: string;
  /** Solo en lugares: si su tipo admite menú digital (sale de los datos). */
  supportsMenu?: boolean;
  /** Solo en lugares con supportsMenu = true. */
  menuEnabled?: boolean;
  photo: Photo | null;
  publicPath: string;
  updatedAt: string;
  publishedAt: string | null;
};

export type AdminItemsResponse = { items: AdminItem[]; total: number };

export type AdminActionKind = "hide" | "unhide" | "delete" | "menu_on" | "menu_off";

/**
 * Una fila de admin_actions, como la entrega GET /admin/actions (el contrato
 * N2.5 no fijaba la forma). Los nombres para mostrar pueden venir vacíos.
 */
export type AdminAction = {
  id: string;
  action: AdminActionKind;
  kind: AdminKind;
  targetId: string;
  targetName?: string;
  /** Ruta pública del objetivo, si todavía tiene ciudad y slug. */
  publicPath?: string;
  adminName?: string;
  reason: string;
  createdAt: string;
};

export type AdminActionsResponse = { actions: AdminAction[] };
