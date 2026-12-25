import type { ReactNode } from "react";
import {
  InfoCircleIcon as InfoCircleBoldDuotone,
  PaletteIcon as PaletteBoldDuotone,
  SettingsIcon as SettingsBoldDuotone,
} from "@solar-icons/react/bold-duotone";

interface Section {
  path: string;
  title: string;
  /** In the list on phones. */
  summary: string;
  icon: ReactNode;
}

/** The first one is shown at /account, except on phones, which show the list there. */
export const SECTIONS: Section[] = [
  {
    path: "/account/settings",
    title: "Display Preferences",
    summary: "Time zone & time format",
    icon: <SettingsBoldDuotone size={18} />,
  },
  {
    path: "/account/appearance",
    title: "Appearance",
    summary: "Dark, light or system",
    icon: <PaletteBoldDuotone size={18} />,
  },
  {
    path: "/account/about",
    title: "About",
    summary: "Source code & licenses",
    icon: <InfoCircleBoldDuotone size={18} />,
  },
];
