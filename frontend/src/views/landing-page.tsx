/* luix-style-ignore: brand hero artwork uses the violet of the logo (#6a35ea → #c4a4ff) */
import { useSearchParams } from "react-router-dom";
import {
  AuthErrorBanner,
  LocalSignInCard,
  LUIXTECH_PORTAL_URL,
  LuixTechLogo,
  cn,
  signInUrl,
  usePendingNavigation,
} from "@luixtech/ui";
import { ArrowRightIcon as ArrowRightLinear } from "@solar-icons/react/linear";
import { Brand } from "@/components/brand";
import { authApi, type AuthConfig } from "@/lib/api";

const ERROR_MESSAGES = {
  access_denied: "This account is not allowed to use this application.",
  account_disabled: "This account no longer has access.",
  provider_unavailable:
    "The identity provider is unavailable right now. Please try again shortly.",
};

interface LandingPageProps {
  config: AuthConfig;
  onSignedIn: () => void;
}

/** What everybody sees who is not signed in. Built like the ones of the other Luix applications. */
export function LandingPage({ config, onSignedIn }: LandingPageProps) {
  const [params] = useSearchParams();
  const errorCode = params.get("error");
  const isLocal = config.mode === "local";
  const signInLink = signInUrl(config.oidcLoginUrl ?? "", errorCode);
  const { pending: signingIn, onNavigate: onSignInClick } =
    usePendingNavigation();

  return (
    <div className="relative flex min-h-dvh [@media(display-mode:standalone)]:min-h-screen flex-col overflow-hidden pt-[env(safe-area-inset-top,0px)]">
      <div
        aria-hidden="true"
        className="pointer-events-none fixed inset-0 [mask-image:radial-gradient(ellipse_75%_65%_at_50%_46%,#000_25%,transparent_100%)] bg-[radial-gradient(#cbd5e1_1px,transparent_1px)] [background-size:24px_24px] dark:bg-[radial-gradient(rgba(255,255,255,0.09)_1px,transparent_1px)]"
      />
      <div
        aria-hidden="true"
        className="pointer-events-none fixed inset-0 bg-[radial-gradient(60%_50%_at_60%_26%,rgba(196,164,255,0.18)_0%,rgba(143,92,255,0.08)_42%,transparent_80%),radial-gradient(75%_60%_at_42%_74%,rgba(106,53,234,0.24)_0%,rgba(79,34,207,0.10)_44%,transparent_82%)]"
      />
      <header className="relative z-20 mx-auto flex h-16 w-full max-w-6xl items-center justify-between gap-3 px-4 sm:px-6">
        <Brand />
        {!isLocal && (
          <a
            href={signInLink}
            onClick={onSignInClick}
            aria-busy={signingIn}
            className={cn(
              "inline-flex h-9 shrink-0 items-center gap-1.5 rounded-full bg-secondary/80 px-4 text-xs font-semibold tracking-tight text-secondary-foreground transition-all duration-200 hover:bg-secondary active:scale-95",
              signingIn && "pointer-events-none opacity-80",
            )}
          >
            {signingIn && (
              <span
                aria-hidden="true"
                className="size-3.5 animate-spin rounded-full border-2 border-current border-t-transparent"
              />
            )}
            {signingIn ? "Signing In..." : "Sign In"}
          </a>
        )}
      </header>

      <main
        className={cn(
          "relative z-10 mx-auto flex w-full max-w-6xl flex-1 flex-col items-center justify-center gap-7 px-4 py-6",
          isLocal ? "sm:px-6 lg:flex-row lg:gap-16 xl:gap-24" : "sm:py-10",
        )}
      >
        <div className="flex flex-col items-center gap-6 sm:gap-7">
          <HeroMark compact={isLocal} />
          <h1 className="text-center text-[clamp(2rem,min(8vw,6svh),3.5rem)] leading-[1.08] font-black tracking-tight whitespace-nowrap select-none">
            Data{" "}
            <span className="bg-gradient-to-r from-[#8f5cff] via-[#7440f0] to-[#4f22cf] bg-clip-text text-transparent dark:from-[#d3bcff] dark:via-[#a57bff] dark:to-[#7f4bf7]">
              At Hand
            </span>
          </h1>
          {!isLocal && (
            <div className="mt-1 flex flex-col items-center gap-3 text-center sm:mt-2">
              <AuthErrorBanner
                errorCode={errorCode}
                messages={ERROR_MESSAGES}
              />
              <a
                href={signInLink}
                onClick={onSignInClick}
                aria-busy={signingIn}
                className={cn(
                  "group inline-flex rounded-full bg-gradient-to-r from-[#6a35ea] via-[#c4a4ff]/70 to-[#6a35ea] p-px shadow-[0_16px_36px_-6px_rgba(15,23,42,0.22),0_0_28px_-4px_rgba(143,92,255,0.35)] transition-all duration-300 hover:scale-[1.03] active:scale-[0.97] dark:shadow-[0_18px_40px_-6px_rgba(0,0,0,0.9),0_0_32px_-4px_rgba(143,92,255,0.4)]",
                  signingIn && "pointer-events-none opacity-85",
                )}
              >
                <span className="flex h-12 items-center gap-3 rounded-full bg-zinc-950 px-8 text-sm font-black tracking-tight text-white transition-colors duration-300 group-hover:bg-zinc-900 sm:h-13 sm:px-10 sm:text-base dark:bg-[#0a0812] dark:group-hover:bg-[#120e20]">
                  {signingIn ? "Signing In..." : "Sign In to Start"}
                  {signingIn ? (
                    <span
                      aria-hidden="true"
                      className="size-4 animate-spin rounded-full border-2 border-[#b08cff] border-t-transparent"
                    />
                  ) : (
                    <ArrowRightLinear
                      size={18}
                      className="text-[#b08cff] transition-transform duration-200 group-hover:translate-x-1"
                    />
                  )}
                </span>
              </a>
            </div>
          )}
        </div>
        {isLocal && (
          <LocalSignInCard
            login={authApi.login}
            onSignedIn={onSignedIn}
            accentClassName="text-[#8f5cff] dark:text-[#b08cff]"
          />
        )}
      </main>

      <footer className="relative z-10 mx-auto flex w-full max-w-6xl flex-col items-center gap-3 px-4 pb-6 pt-4 sm:px-6 sm:pb-8">
        <a
          href={LUIXTECH_PORTAL_URL}
          target="_blank"
          rel="noopener noreferrer"
          aria-label="Visit LuixTech"
          className="group flex flex-col items-center gap-1.5 opacity-90 transition-opacity hover:opacity-100"
        >
          <span className="text-[10px] font-semibold tracking-widest text-muted-foreground/70 uppercase">
            A product by
          </span>
          <LuixTechLogo size={22} showText />
        </a>
        <p className="text-xs text-muted-foreground/60">© 2026 Luix DB Admin</p>
      </footer>
    </div>
  );
}

const OUTLINE =
  "M154 70H250A186 186 0 0 1 250 442H154A44 44 0 0 1 110 398V114A44 44 0 0 1 154 70Z";

/**
 * The logo with a halo, and a light that travels around its outline. It is smaller next to the
 * sign-in card. The sharp parts have no filter, because Safari draws filtered elements in a low
 * resolution.
 */
function HeroMark({ compact }: { compact: boolean }) {
  return (
    <div
      aria-hidden="true"
      className={cn(
        "pointer-events-none relative shrink-0 select-none",
        compact
          ? "size-[112px] sm:size-[148px] lg:size-[min(38svh,276px)]"
          : "size-[min(60vw,38svh,300px)]",
      )}
    >
      <div className="absolute top-2 right-2 size-1/2 animate-pulse rounded-full bg-[#c4a4ff]/30 blur-[58px] [animation-duration:5s] motion-reduce:animate-none" />
      <div className="absolute bottom-2 left-2 size-2/3 animate-pulse rounded-full bg-[#6a35ea]/30 blur-[62px] [animation-duration:6s] motion-reduce:animate-none dark:bg-[#6a35ea]/45" />
      <img
        src="/logo.svg"
        alt=""
        draggable={false}
        className="absolute inset-0 size-full translate-y-[18px] opacity-25 blur-[30px] dark:opacity-35 dark:brightness-0"
      />
      <img
        src="/logo.svg"
        alt=""
        draggable={false}
        className="relative size-full"
      />
      <svg
        viewBox="62 48 416 416"
        fill="none"
        className="absolute inset-0 size-full overflow-visible motion-reduce:hidden"
      >
        <defs>
          <linearGradient
            id="hero-beam"
            x1="110"
            y1="442"
            x2="436"
            y2="70"
            gradientUnits="userSpaceOnUse"
          >
            <stop offset="0%" stopColor="#8f5cff" stopOpacity="0.3" />
            <stop offset="55%" stopColor="#d9c7ff" stopOpacity="0.9" />
            <stop offset="100%" stopColor="#ffffff" />
          </linearGradient>
          <filter
            id="hero-beam-glow"
            x="-30%"
            y="-30%"
            width="160%"
            height="160%"
          >
            <feGaussianBlur stdDeviation="6" />
          </filter>
        </defs>
        <g
          stroke="url(#hero-beam)"
          strokeLinecap="round"
          strokeDasharray="170 830"
        >
          <animate
            attributeName="stroke-dashoffset"
            from="1000"
            to="0"
            dur="6s"
            repeatCount="indefinite"
          />
          <path
            d={OUTLINE}
            pathLength={1000}
            strokeWidth="5"
            filter="url(#hero-beam-glow)"
          />
          <path d={OUTLINE} pathLength={1000} strokeWidth="3.2" />
        </g>
      </svg>
    </div>
  );
}
