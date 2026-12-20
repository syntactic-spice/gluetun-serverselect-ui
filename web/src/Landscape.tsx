// A local SVG illustration keeps the dashboard usable on an isolated network.
const palettes = {
  day: {
    sky: ["#364943", "#8e9169", "#d59755"],
    ridges: ["#72785b", "#53695a", "#42594f", "#334c43"],
    water: "#6b806a",
    reflection: "#d1ad61",
    trees: ["#243d36", "#192f2a"],
    glow: "#fabd2f",
  },
  dusk: {
    sky: ["#242d4b", "#875777", "#ffad69"],
    ridges: ["#66516b", "#494566", "#343b58", "#25354b"],
    water: "#92748a",
    reflection: "#ffba83",
    trees: ["#1d2b40", "#141f30"],
    glow: "#ff8951",
  },
  storm: {
    sky: ["#263443", "#546578", "#a4b6bc"],
    ridges: ["#536475", "#415462", "#344755", "#283c49"],
    water: "#6a8593",
    reflection: "#c7e6ec",
    trees: ["#1f313e", "#142430"],
    glow: "#d1edff",
  },
};

export function Landscape({ scene }: { scene: keyof typeof palettes }) {
  const { sky, ridges, water, reflection, trees, glow } = palettes[scene];
  return (
    <svg
      aria-hidden="true"
      className="landscape"
      data-scene={scene}
      viewBox="0 0 660 220"
      preserveAspectRatio="xMaxYMax slice"
    >
      <defs>
        <linearGradient id="sky" x2="0" y2={scene === "day" ? 1 : 0.56}>
          <stop stopColor={sky[0]} />
          <stop offset=".61" stopColor={sky[1]} />
          <stop offset="1" stopColor={sky[2]} />
        </linearGradient>
        <radialGradient id="glow">
          <stop stopColor={glow} stopOpacity=".45" />
          <stop offset="1" stopColor={glow} stopOpacity="0" />
        </radialGradient>
        <path
          id="pine"
          d="M0 0-4 12-2 11-7 21-4 20-10 32-6 30-13 43-2 41-2 49H2V41L13 43 6 30 10 32 4 20 7 21 2 11 4 12Z"
        />
      </defs>
      <path fill="url(#sky)" d="M0 0h660v220H0z" />
      {scene === "day" && (
        <>
          <circle cx="464" cy="90" r="134" fill="url(#glow)" />
          <circle cx="464" cy="90" r="45" fill="#f8c767" />
          <g fill="#f9dc9d" opacity=".55">
            <path d="M311 67h74l-12 2h-76zm30 7h90l-18 2h-84zm131 14h95l-30 3h-74zm23-6h39l32 1h-80z" />
          </g>
        </>
      )}
      {scene === "dusk" && (
        <>
          <ellipse cx="457" cy="128" rx="164" ry="94" fill="url(#glow)" />
          <g fill="#fff0c5">
            <path d="M514 26a21 21 0 1 0 24 28 23 23 0 0 1-24-28Z" />
            <path d="m405 34 1.3 4.7L411 40l-4.7 1.3L405 46l-1.3-4.7L399 40l4.7-1.3Z" />
            {Array.from({ length: 30 }, (_, i) => (
              <circle
                key={i}
                cx={300 + ((i * 137) % 357)}
                cy={8 + ((i * i * 11) % 61)}
                r={i % 4 === 0 ? 1.35 : 0.8}
                opacity={0.5 + (i % 5) / 10}
              />
            ))}
          </g>
          <path
            fill="#ffbb91"
            opacity=".5"
            d="M350 80h113l-28 3h-95zm75 15h94l-16 3h-102zm63-24h90l-20 2h-84z"
          />
        </>
      )}
      {scene === "storm" && (
        <>
          <ellipse cx="467" cy="78" rx="114" ry="90" fill="url(#glow)" />
          <g stroke="#c9deed" strokeWidth="1.3" opacity=".35">
            {Array.from({ length: 45 }, (_, i) => (
              <path
                key={i}
                d={`M${300 + ((i * 71) % 375)} ${40 + ((i * 29) % 72)}l-8 16`}
              />
            ))}
          </g>
          <path
            fill="#39495c"
            d="M0 0H660V37Q637 57 601 47Q564 72 530 52Q508 64 474 50Q447 64 426 55Q397 70 358 49Q318 61 299 41H0Z"
          />
          <path fill="#fff0b7" d="m480 39-36 41 21-4-19 39 43-53-23 5 29-28Z" />
          <path
            fill="#253443"
            d="M0 0H660V22Q626 38 590 28Q552 51 519 34Q492 53 459 40Q428 49 401 33Q355 51 317 28Q258 46 211 24H0Z"
          />
        </>
      )}
      <path
        fill={ridges[0]}
        d="M0 40 180 138 292 102 306 104 356 85 398 108 430 119 444 111 466 121 529 81 551 91 607 49 660 62V220H0Z"
      />
      <path
        fill={ridges[1]}
        d="M0 72 186 92 235 76 263 95 284 105 320 131 358 119 370 114 395 122 425 139 453 144 498 127 520 116 544 121 585 94 615 88 660 56V220H0Z"
      />
      <path
        fill={ridges[2]}
        d="M0 122 231 114 283 129 300 134 361 163 398 151 419 157 445 165 513 148 574 113 601 106 660 86V220H0Z"
      />
      <path
        fill={ridges[3]}
        d="M0 68 203 103 267 114 330 146 344 150 421 183 466 182 517 164 538 165 588 142 660 137V220H0Z"
      />
      <path fill={water} d="m373 181 156-1-66 7 37 4-112 19 68-19-36-3z" />
      <path
        stroke={reflection}
        strokeWidth="1.7"
        d="M441 182h41m-42 4h25m-13 5h26m-42 5h23"
      />
      <g fill={trees[0]}>
        {Array.from({ length: 90 }, (_, i) => {
          const x = 180 + i * 5.5,
            y = 200 - Math.abs(x - 429) * 0.32;
          const scale = 0.24 + ((i * 17) % 23) / 63;
          return (
            <use
              key={i}
              href="#pine"
              transform={`translate(${x} ${y - scale * 44}) scale(${scale})`}
            />
          );
        })}
        <path d="M0 54 203 123 429 197 660 121v99H0Z" />
      </g>
      <g fill={trees[1]}>
        {Array.from({ length: 40 }, (_, i) => {
          const x = 218 + i * 12;
          const y = 232 - Math.abs(x - 418) * 0.27;
          const scale =
            (0.2 + ((i * 9) % 17) / 19) * (1 + Math.abs(x - 427) / 190);
          return (
            <use
              key={i}
              href="#pine"
              transform={`translate(${x} ${y - scale * 44}) scale(${scale})`}
            />
          );
        })}
        <path d="M0 125 247 176 418 224 660 157v63H0Z" />
      </g>
      {scene === "day" && (
        <g fill="none" stroke="#384138" strokeWidth="2" strokeLinecap="round">
          <path d="m357 54 8 4 7-6m5-9 6 3 5-5m6 18 5 2 5-4" />
        </g>
      )}
    </svg>
  );
}
