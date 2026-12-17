// A local SVG illustration keeps the dashboard usable on an isolated network.
export function Landscape() {
  return (
    <svg
      aria-hidden="true"
      className="landscape"
      viewBox="0 0 660 220"
      preserveAspectRatio="xMaxYMax slice"
    >
      <defs>
        <linearGradient id="sky" x2="0" y2="1">
          <stop stopColor="#364943" />
          <stop offset=".61" stopColor="#8e9169" />
          <stop offset="1" stopColor="#d59755" />
        </linearGradient>
        <radialGradient id="glow">
          <stop stopColor="#fabd2f" stopOpacity=".45" />
          <stop offset="1" stopColor="#fabd2f" stopOpacity="0" />
        </radialGradient>
        <path
          id="pine"
          d="M0 0-4 12-2 11-7 21-4 20-10 32-6 30-13 43-2 41-2 49H2V41L13 43 6 30 10 32 4 20 7 21 2 11 4 12Z"
        />
      </defs>
      <path fill="url(#sky)" d="M0 0h660v220H0z" />
      <circle cx="464" cy="90" r="134" fill="url(#glow)" />
      <circle cx="464" cy="90" r="45" fill="#f8c767" />
      <g fill="#f9dc9d" opacity=".55">
        <path d="M311 67h74l-12 2h-76zm30 7h90l-18 2h-84zm131 14h95l-30 3h-74zm23-6h39l32 1h-80z" />
      </g>
      <path
        fill="#72785b"
        d="M0 40 180 138 292 102 306 104 356 85 398 108 430 119 444 111 466 121 529 81 551 91 607 49 660 62V220H0Z"
      />
      <path
        fill="#53695a"
        d="M0 72 186 92 235 76 263 95 284 105 320 131 358 119 370 114 395 122 425 139 453 144 498 127 520 116 544 121 585 94 615 88 660 56V220H0Z"
      />
      <path
        fill="#42594f"
        d="M0 122 231 114 283 129 300 134 361 163 398 151 419 157 445 165 513 148 574 113 601 106 660 86V220H0Z"
      />
      <path
        fill="#334c43"
        d="M0 68 203 103 267 114 330 146 344 150 421 183 466 182 517 164 538 165 588 142 660 137V220H0Z"
      />
      <path fill="#6b806a" d="m373 181 156-1-66 7 37 4-112 19 68-19-36-3z" />
      <path
        stroke="#d1ad61"
        strokeWidth="1.7"
        d="M441 182h41m-42 4h25m-13 5h26m-42 5h23"
      />
      <g fill="#243d36">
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
      <g fill="#192f2a">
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
      <g fill="none" stroke="#384138" strokeWidth="2" strokeLinecap="round">
        <path d="m357 54 8 4 7-6m5-9 6 3 5-5m6 18 5 2 5-4" />
      </g>
    </svg>
  );
}
