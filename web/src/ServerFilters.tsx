import { useMemo, useState } from "react";
import { ChevronDown } from "lucide-react";
import { Button } from "./components/ui/button";
import { Modal } from "./Modal";
import {
  features,
  fields,
  type Field,
  type Filters,
  type Server,
} from "./model";

const collator = new Intl.Collator("en", { numeric: true });
const pageSize = 150;

interface Props {
  servers: Server[];
  value: Filters;
  onChange: (value: Filters) => void;
}

// Derive controls from the full catalog so narrowing results never hides
// another filter. Keep stale defaults visible until the user clears them.
export function ServerFilters({ servers, value, onChange }: Props) {
  const [open, setOpen] = useState<Field>();
  const [limit, setLimit] = useState(pageSize);
  const [query, setQuery] = useState("");
  const options = useMemo(
    () =>
      fields.map(([key, attr, label]) => {
        const values = new Map<string, string>();
        for (const server of servers) {
          const entry = server[attr];
          if (!entry) continue;
          for (const item of Array.isArray(entry) ? entry : [entry])
            values.set(String(item).toLowerCase(), String(item));
        }
        return { key, label, values };
      }),
    [servers],
  );
  const toggles = useMemo(
    () =>
      features.filter(
        ([key, attr]) => value[key] || servers.some((s) => s[attr]),
      ),
    [servers, value],
  );
  const active = options.find((o) => o.key === open);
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
      {options.map(({ key, label, values }) => {
        const chosen = value[key] ?? [];
        if (!values.size && !chosen.length) return null;
        return (
          <Button
            key={key}
            variant="outline"
            size="sm"
            className="filter-choice"
            aria-haspopup="dialog"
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
      {toggles.map(([key, , label]) => (
        <label key={key}>
          <input
            type="checkbox"
            checked={!!value[key]}
            onChange={(e) => onChange({ ...value, [key]: e.target.checked })}
          />
          {label}
        </label>
      ))}
      {active && (
        <Modal title={active.label} close={() => setOpen(undefined)}>
          {choices.length > 10 && (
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
          <div className="flex justify-between items-center gap-2 mt-4">
            <Button variant="ghost" onClick={() => change(active.key, [])}>
              Clear
            </Button>
            <Button onClick={() => setOpen(undefined)}>Done</Button>
          </div>
        </Modal>
      )}
    </>
  );
}
