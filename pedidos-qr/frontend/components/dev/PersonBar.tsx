// Barra "Estás como: {nombre}" para elegir la persona de prueba (contracts.md
// N2.6), con enlaces de prueba para moverse entre pantallas. Va arriba en las
// páginas públicas (la monta SiteHeader y la página de lugar o evento),
// /publicar, /panel/... y /admin:
//
//   import { PersonBar } from "@/components/dev/PersonBar";
//   <PersonBar />
//
// Es un componente de servidor: lee la cookie y la lista de la API dentro de
// su propio <Suspense>, así que se puede poner en cualquier layout o página de
// servidor sin bloquear el resto. Fuera de desarrollo no pinta nada.

import { Suspense } from "react";

import { devNavLinks, devPersonsEnabled, findDevPerson } from "@/lib/dev/person";
import { currentDevPersonId, getDevPersons } from "@/lib/dev/server";

import { PersonMenu } from "./PersonMenu";

export function PersonBar() {
  if (!devPersonsEnabled()) return null;
  return (
    <Suspense fallback={<div aria-hidden="true" className="h-11 bg-[#17231F]" />}>
      <PersonBarLoader />
    </Suspense>
  );
}

async function PersonBarLoader() {
  const [result, id] = await Promise.all([getDevPersons(), currentDevPersonId()]);
  const persons = result.kind === "ok" ? result.persons : [];
  const current = findDevPerson(persons, id);
  return (
    <PersonMenu
      persons={persons}
      current={current}
      unavailable={result.kind === "unavailable"}
      links={devNavLinks(current)}
    />
  );
}
