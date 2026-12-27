"use client";

// Buscador de ciudades y pueblos del inicio (contracts.md N1.4). Con JavaScript
// muestra sugerencias (patrón combobox de ARIA); sin JavaScript el formulario
// manda ?q= al inicio y el servidor redirige a la ciudad.

import { useRouter } from "next/navigation";
import { useId, useState, type KeyboardEvent } from "react";

import { searchRegions, type RegionSuggestion } from "@/lib/plataforma/search";

export function RegionSearch({ regions, initialQuery = "" }: { regions: RegionSuggestion[]; initialQuery?: string }) {
  const router = useRouter();
  const id = useId();
  const listId = `${id}-lista`;
  const [query, setQuery] = useState(initialQuery);
  const [open, setOpen] = useState(false);
  const [active, setActive] = useState(-1);

  const results = searchRegions(query, regions);
  const expanded = open && results.length > 0;

  function go(s: RegionSuggestion) {
    setOpen(false);
    setQuery(s.name);
    router.push(`/${s.slug}`);
  }

  function onKeyDown(e: KeyboardEvent<HTMLInputElement>) {
    if (e.key === "ArrowDown") {
      e.preventDefault();
      setOpen(true);
      setActive((i) => (results.length === 0 ? -1 : (i + 1) % results.length));
    } else if (e.key === "ArrowUp") {
      e.preventDefault();
      setOpen(true);
      setActive((i) => (results.length === 0 ? -1 : (i - 1 + results.length) % results.length));
    } else if (e.key === "Escape") {
      setOpen(false);
      setActive(-1);
    } else if (e.key === "Enter" && expanded && active >= 0) {
      e.preventDefault();
      go(results[active]);
    }
  }

  return (
    <form
      role="search"
      action="/"
      method="get"
      className="relative w-full"
      onSubmit={(e) => {
        const first = searchRegions(query, regions, 1)[0];
        if (query.trim() && first) {
          e.preventDefault();
          go(first);
        }
      }}
    >
      <label htmlFor={`${id}-q`} className="mb-2 block text-base font-bold">
        Busca una ciudad o un pueblo
      </label>
      <div className="flex gap-2">
        <input
          id={`${id}-q`}
          name="q"
          type="search"
          autoComplete="off"
          placeholder="Escribe una ciudad"
          role="combobox"
          aria-expanded={expanded}
          aria-controls={listId}
          aria-autocomplete="list"
          aria-activedescendant={expanded && active >= 0 ? `${id}-op-${active}` : undefined}
          value={query}
          onChange={(e) => {
            setQuery(e.target.value);
            setOpen(true);
            setActive(-1);
          }}
          onFocus={() => setOpen(true)}
          onBlur={() => setOpen(false)}
          onKeyDown={onKeyDown}
          className="min-h-[58px] w-full min-w-0 rounded-[14px] border-2 border-[#17231F] bg-white px-4 text-lg text-[#17231F] placeholder:text-[#5F6E68]"
        />
        <button
          type="submit"
          className="min-h-[58px] shrink-0 cursor-pointer rounded-[14px] bg-[#17231F] px-5 text-lg font-bold text-white"
        >
          Buscar
        </button>
      </div>
      <ul
        id={listId}
        role="listbox"
        aria-label="Ciudades y pueblos"
        hidden={!expanded}
        className="absolute inset-x-0 top-full z-20 m-0 mt-2 list-none overflow-hidden rounded-[14px] border border-[#D9DEDA] bg-white p-1 text-[#17231F] shadow-lg"
      >
        {results.map((s, i) => (
          <li
            key={`${s.kind}-${s.slug}`}
            id={`${id}-op-${i}`}
            role="option"
            aria-selected={i === active}
            // mousedown en vez de click: el input pierde el foco antes del click.
            onMouseDown={(e) => {
              e.preventDefault();
              go(s);
            }}
            className={`flex min-h-12 cursor-pointer flex-col justify-center rounded-[10px] px-3 py-2 ${
              i === active ? "bg-[#E3EEE8]" : "hover:bg-[#F1F6F3]"
            }`}
          >
            <span className="text-[17px] font-bold">{s.name}</span>
            <span className="text-[15px] text-[#44534D]">{s.detail}</span>
          </li>
        ))}
      </ul>
    </form>
  );
}
