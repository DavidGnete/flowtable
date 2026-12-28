import { ActionLog, AdminFiltersBar, AdminHeader, AdminNotice, AdminTabs, ItemList } from "@/components/admin/AdminView";
import { getAdminActions, getAdminItems } from "@/components/admin/api.server";
import { parseAdminFilters, type AdminFilters } from "@/components/admin/filters";

// Depende de la persona (cookie) y de los filtros de la URL: siempre por petición.
export const instant = false;

export default async function AdminPage({ searchParams }: PageProps<"/admin">) {
  const filters = parseAdminFilters(await searchParams);
  return (
    <main className="mx-auto flex w-full max-w-6xl flex-1 flex-col gap-6 px-5 pt-4 pb-12">
      {filters.tab === "registro" ? await LogTab({ filters }) : await ItemsTab({ filters })}
    </main>
  );
}

// Si la persona no es admin (o no hay persona), solo se ven el título y el
// aviso: ni explicación, ni pestañas, ni filtros.

async function ItemsTab({ filters }: { filters: AdminFilters }) {
  const res = await getAdminItems(filters);
  if (res.kind !== "ok") {
    return (
      <>
        <AdminHeader />
        <AdminNotice result={res} />
      </>
    );
  }
  return (
    <>
      <AdminHeader intro />
      <AdminTabs filters={filters} />
      <AdminFiltersBar filters={filters} />
      <ItemList filters={filters} result={res.data} />
    </>
  );
}

async function LogTab({ filters }: { filters: AdminFilters }) {
  const res = await getAdminActions();
  if (res.kind !== "ok") {
    return (
      <>
        <AdminHeader />
        <AdminNotice result={res} />
      </>
    );
  }
  return (
    <>
      <AdminHeader intro />
      <AdminTabs filters={filters} />
      <ActionLog actions={res.data} />
    </>
  );
}
