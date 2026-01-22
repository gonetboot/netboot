// SPDX-License-Identifier: Apache-2.0

// How a machine can be doing, and how that is said in a word. The server works out which it is (services/states).
export type State =
  | "nothing" // neither it nor its group says what it boots
  | "ready" // it installs or starts something when it next boots
  | "cannot_boot" // it would, but what it is set to boot is not finished
  | "booting"
  | "installing"
  | "silent" // it was installing, and nothing has been heard for long
  | "stopped"
  | "installed"
  | "own_disk"; // it boots from its own disk, and nothing was installed on it from here

export interface StateWords {
  word: string;
  icon: string;
  tone?: Tone;
}
export type Tone = "success" | "danger" | "warning" | "primary";

export const STATES: Record<State, StateWords> = {
  nothing: { word: "Nothing yet", icon: "slash-lg" },
  ready: { word: "Next boot", icon: "arrow-down-short", tone: "primary" },
  cannot_boot: { word: "Can’t boot", icon: "exclamation-lg", tone: "danger" },
  booting: { word: "Booting", icon: "arrow-down-short", tone: "primary" },
  installing: { word: "Installing", icon: "arrow-down-short", tone: "primary" },
  silent: { word: "No word", icon: "question-lg", tone: "warning" },
  stopped: { word: "Stopped", icon: "exclamation-lg", tone: "danger" },
  installed: { word: "Installed", icon: "check-lg", tone: "success" },
  own_disk: { word: "Own disk", icon: "hdd" },
};
