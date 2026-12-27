import Link from "next/link";

import { SiteHeader } from "@/components/plataforma/basics";
import { TITLE_FONT } from "@/components/plataforma/fonts";
import { platformName } from "@/lib/plataforma/config";

// Ciudad, departamento, lugar o evento que no existe o no está publicado. No
// dice cuál de las dos cosas pasa (contracts.md N1.2).
export default function PublicNotFound() {
  return (
    <>
      <title>{`No encontramos esta página · ${platformName()}`}</title>
      <SiteHeader />
      <main className="mx-auto flex w-full max-w-xl flex-1 flex-col gap-4 px-5 pt-10 pb-16">
        <h1 className={`${TITLE_FONT} m-0 text-[40px] leading-none font-extrabold`}>No encontramos esta página</h1>
        <p className="m-0 text-lg">
          Puede que la dirección esté mal escrita o que la página ya no esté publicada.
        </p>
        <div className="flex flex-col gap-3 sm:flex-row">
          <Link
            href="/descubrir"
            className="flex min-h-[58px] flex-1 items-center justify-center rounded-[14px] bg-[#0B5D4B] px-5 text-lg font-bold text-white no-underline"
          >
            Descubrir lugares
          </Link>
          <Link
            href="/"
            className="flex min-h-[58px] flex-1 items-center justify-center rounded-[14px] bg-[#E3EEE8] px-5 text-lg font-bold text-[#17231F] no-underline"
          >
            Buscar una ciudad
          </Link>
        </div>
      </main>
    </>
  );
}
