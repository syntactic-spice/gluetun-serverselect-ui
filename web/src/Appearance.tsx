import { useLayoutEffect, useState } from "react";
import { Check, Monitor, Moon, Palette, Sun } from "lucide-react";
import { Button } from "./components/ui/button";
import type { State } from "./model";
import type { Action } from "./api";

const palettes = [
  "Gruvbox",
  "Midnight",
  "Orchid",
  "Evergreen",
  "Ember",
  "Glacier",
  "Rosewater",
];
const modes = { light: Sun, dark: Moon, system: Monitor };

function paletteName(value: string | null | undefined) {
  return palettes.find((name) => name.toLowerCase() === value?.toLowerCase());
}

export function Appearance({
  state,
  disabled,
  send,
}: {
  state?: State;
  disabled: boolean;
  send: (action: Action) => void;
}) {
  const fallback = paletteName(state?.instanceTheme) ?? "Gruvbox";
  const override = paletteName(state?.themeOverride);
  const [preview, setPreview] = useState<string>();
  const mode = state?.themeMode ?? "dark";
  const selected = override ?? fallback;
  const palette = preview ?? selected;

  useLayoutEffect(() => {
    const root = document.documentElement;
    const media = window.matchMedia("(prefers-color-scheme: light)");
    function apply() {
      root.dataset.palette = palette;
      root.dataset.theme =
        mode === "system" ? (media.matches ? "light" : "dark") : mode;
      document
        .querySelector('meta[name="theme-color"]')
        ?.setAttribute("content", getComputedStyle(root).backgroundColor);
    }
    apply();
    if (mode === "system") {
      media.addEventListener("change", apply);
      return () => media.removeEventListener("change", apply);
    }
  }, [mode, palette]);

  function choose(themeOverride = "") {
    setPreview(undefined);
    send({ action: "settings", themeOverride });
  }

  return (
    <>
      <Button
        variant="outline"
        size="icon"
        popoverTarget="appearance"
        title="Appearance"
        aria-label="Appearance"
      >
        <Palette />
      </Button>
      <div
        id="appearance"
        popover="auto"
        onToggle={() => setPreview(undefined)}
        className="rounded-xl border border-edge bg-panel p-3"
      >
        <div
          className="flex gap-1 mb-3"
          role="group"
          aria-label="Appearance mode"
        >
          {Object.entries(modes).map(([name, Icon]) => (
            <Button
              key={name}
              size="sm"
              variant={mode === name ? "default" : "ghost"}
              aria-pressed={mode === name}
              disabled={disabled}
              onClick={() => send({ action: "settings", themeMode: name })}
            >
              <Icon />
              {name[0].toUpperCase() + name.slice(1)}
            </Button>
          ))}
        </div>
        <div role="group" aria-label="Palette">
          {palettes.map((name) => (
            <Button
              key={name}
              variant="ghost"
              className="w-full justify-start"
              aria-pressed={name === selected}
              disabled={disabled}
              onMouseEnter={() => setPreview(name)}
              onMouseLeave={() => setPreview(undefined)}
              onClick={() => choose(name)}
            >
              <span
                className="size-4 rounded-full bg-accent"
                data-palette={name}
              />
              {name}
              {name === selected && <Check className="ml-auto" />}
            </Button>
          ))}
        </div>
        <p className="text-center text-xs text-(--muted) mt-2">
          Shared by everyone using this instance
        </p>
        {override && (
          <Button
            size="sm"
            variant="ghost"
            className="w-full mt-2"
            disabled={disabled}
            onClick={() => choose()}
          >
            Use instance default ({fallback})
          </Button>
        )}
      </div>
    </>
  );
}
