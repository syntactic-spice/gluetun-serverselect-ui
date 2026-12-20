import { useMemo, useState } from "react";
import { ChevronDown } from "lucide-react";
import { Button } from "./components/ui/button";
import { Modal } from "./Modal";
import {
  filterOptions,
  hasMoreOptions,
  type Field,
  type Filters,
  type Server,
} from "./model";

const collator = new Intl.Collator("en", { numeric: true });
const pageSize = 150;

interface Props {
  servers: Server[];
  search: string;
  ids: string[] | null;
  value: Filters;
  onChange: (value: Filters) => void;
  onClear: (keep: Field) => void;
}

// Derive controls from the full catalog so narrowing results never hides
// another filter. Keep stale defaults visible until the user clears them.
export function ServerFilters({
  servers,
  search,
  ids,
  value,
  onChange,
  onClear,
}: Props) {
  const [open, setOpen] = useState<Field>();
  const [limit, setLimit] = useState(pageSize);
  const [query, setQuery] = useState("");
  const { options, toggles } = useMemo(
    () => filterOptions(servers, search, ids, value),
    [servers, search, ids, value],
  );
  const active = options.find((o) => o.key === open);
  const restricted = useMemo(
    () => active && hasMoreOptions(servers, active),
    [servers, active],
  );
  const selected = new Set(
    active ? value[active.key]?.map((v) => String(v).toLowerCase()) : [],
  );
  const choices = useMemo(() => {
    if (!active) return [];
    const all = new Map(active.values);
    for (const item of value[active.key] ?? []) {
      const key = String(item).toLowerCase();
      if (!all.has(key)) all.set(key, String(item));
    }
    return [...all].sort(([, a], [, b]) => collator.compare(a, b));
  }, [active, value]);
  const term = query.trim().toLowerCase();
  const matching = term
    ? choices.filter(([key]) => key.includes(term))
    : choices;
  function change(key: Field, entries: string[]) {
    onChange({
      ...value,
      [key]: key === "numbers" ? entries.map(Number) : entries,
    });
  }
  return (
    <>
      <div className="filter-fields">
        {options.map(({ key, label, values, visible }) => {
          const chosen = value[key] ?? [];
          if (!visible) return null;
          return (
            <Button
              key={key}
              variant="outline"
              size="sm"
              className="filter-choice"
              aria-haspopup="dialog"
              disabled={!values.size && !chosen.length}
              onClick={() => {
                setOpen(key);
                setQuery("");
                setLimit(pageSize);
              }}
            >
              {label}
              <span className={chosen.length ? "text-accent" : ""}>
                {chosen.length > 1
                  ? chosen.length + " selected"
                  : (chosen[0] ?? "Any")}
              </span>
              <ChevronDown />
            </Button>
          );
        })}
      </div>
      <div className="filter-toggles">
        {toggles.map(({ key, label, disabled }) => (
          <label key={key}>
            <input
              type="checkbox"
              checked={!!value[key]}
              disabled={disabled}
              onChange={(e) => onChange({ ...value, [key]: e.target.checked })}
            />
            {label}
          </label>
        ))}
      </div>
      {active && (
        <Modal title={active.label} close={() => setOpen(undefined)}>
          {(choices.length > 10 || query) && (
            <div className="search w-full mb-3">
              <input
                type="search"
                aria-label={"Search " + active.label}
                placeholder="Search options…"
                value={query}
                onChange={(e) => setQuery(e.target.value)}
              />
            </div>
          )}
          <div className="filter-options">
            {matching.slice(0, limit).map(([key, text]) => (
              <label key={key}>
                <input
                  type="checkbox"
                  checked={selected.has(key)}
                  onChange={(e) => {
                    const entries = (value[active.key] ?? []).map(String);
                    change(
                      active.key,
                      e.target.checked
                        ? [...entries, text]
                        : entries.filter((v) => v.toLowerCase() !== key),
                    );
                  }}
                />
                {text}
                {!active.values.has(key) && " (unavailable)"}
              </label>
            ))}
            {!matching.length && "No matching options."}
            {matching.length > limit && (
              <Button
                variant="ghost"
                onClick={() => setLimit(limit + pageSize)}
              >
                Show more
              </Button>
            )}
          </div>
          <div className="flex flex-wrap items-center gap-1 mt-4">
            <Button
              size="sm"
              className="px-2"
              variant="ghost"
              onClick={() => change(active.key, [])}
            >
              Clear field
            </Button>
            <Button
              size="sm"
              className="px-2"
              onClick={() => onClear(active.key)}
            >
              Clear others
            </Button>
            <Button
              size="sm"
              className="ml-auto"
              variant="outline"
              onClick={() => setOpen(undefined)}
            >
              Done
            </Button>
          </div>
          {restricted && (
            <div className="mt-2 text-xs text-(--muted)" role="status">
              Clear others to see more options
            </div>
          )}
        </Modal>
      )}
    </>
  );
}
