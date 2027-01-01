// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from "vitest";

import { openApp, settled, type Opened } from "@/__tests__/app";
import { refuse, signedIn, type Answer } from "@/__tests__/server";
import type { Driver } from "@/features/media/api";
import { inWindow, loadersOf, opened, OFFERS, read, said } from "@/features/media/__tests__/systems";

const driverOf = (id: string, name: string, more: Partial<Driver> = {}, since = 10240): Driver => ({
  id,
  name,
  file: `${id}.inf`,
  maker: "Red Hat, Inc.",
  kind: "network",
  bytes: 852_514,
  variants: [
    { since: 22000, arches: ["x86_64"], version: "100.103.104.30200", date: "2000-07-22", bytes: 433_029 },
    { since, arches: ["x86_64"], version: "100.103.104.30200", date: "2000-07-22", bytes: 419_485 },
  ],
  ...more,
});
const NETKVM = driverOf("red-hat-inc-netkvm", "Red Hat VirtIO Ethernet Adapter");
const VIOSTOR = driverOf("red-hat-inc-viostor", "Red Hat VirtIO SCSI controller", { kind: "storage" }, 17763);

const ALL = "GET /drivers";
const open = (drivers: Driver[], more: Record<string, Answer> = {}): Promise<Opened> =>
  openApp("/media?show=drivers", {
    "GET /auth": signedIn({ role: "operator" }),
    "GET /media": { items: [] },
    "GET /media/bootloaders": loadersOf(),
    "GET /media/store": { items: OFFERS, updated: "2000-12-19" },
    [ALL]: { items: drivers },
    ...more,
  });
const rows = (page: Opened): string[] => page.app.findAll("main .nb-row").map(read);
const holds = (...files: File[]): object => ({ dataTransfer: { types: ["Files"], files } });
const ZIP = new File(["a driver"], "virtio.zip");

describe("the drivers for Windows", () => {
  it("are said to be from whom, and what they are only for", async () => {
    const page = await open([
      NETKVM,
      VIOSTOR,
      driverOf("others-card", "A card", {
        maker: "",
        kind: "other",
        bytes: 1000,
        variants: [{ since: 30000, arches: ["aarch64"], version: "", date: null, bytes: 1000 }],
      }),
    ]);
    expect(rows(page)).toEqual([
      "Red Hat VirtIO Ethernet Adapter Red Hat, Inc., 100.103.104.30200 of July 22, 2000 Network card 853 KB Remove",
      "Red Hat VirtIO SCSI controller Red Hat, Inc., 100.103.104.30200 of July 22, 2000, for Windows Server 2019 and later Disk controller 853 KB Remove",
      "A card for Windows from build 30000 on, for Arm Other 1 KB Remove",
    ]);
  });

  it("are shown on the page of the media", async () => {
    const page = await open([NETKVM]);
    const segment = async (name: string): Promise<void> => {
      const label = page.app.findAll(".nb-segments label, .nb-segments button").find((one) => one.text() === name)!;
      const radio = label.find("input");
      await (radio.exists() ? radio.setValue() : label.trigger("click"));
      await settled();
    };
    await segment("Systems");
    expect([page.at(), rows(page).join(" ").includes(NETKVM.name)]).toEqual(["/media", false]);
    await segment("Windows drivers");
    expect([page.at(), rows(page).join(" ").includes(NETKVM.name)]).toEqual(["/media?show=drivers", true]);
  });

  it("are added out of what somebody drops, and those that are of no use are named", async () => {
    const page = await open([], {
      "POST /drivers": {
        added: [NETKVM, VIOSTOR],
        left_out: [{ name: "disk.inf", why: "Nobody has signed it, and Windows takes no such driver." }],
      },
    });
    expect(page.app.get("main").text()).toContain("No drivers yet");
    await page.press("Add drivers");
    expect(page.app.get("dialog [type=submit]").attributes("disabled")).toBeDefined();
    await page.app.get("dialog").trigger("drop", holds(ZIP, new File(["more"], "more.zip")));
    expect(inWindow(page, ".nb-drop")).toContain("2 files 12 bytes");
    await page.app.get("dialog").trigger("drop", holds(ZIP));
    expect(inWindow(page, ".nb-drop")).toContain("virtio.zip 8 bytes");

    page.server.answers[ALL] = { items: [NETKVM, VIOSTOR] };
    await page.press("Add them");
    await settled();
    const sent = page.server.asked.mock.calls.find(
      ([request]) => request === "POST /drivers",
    )![1] as unknown as FormData;
    expect(sent.getAll("file")).toEqual([ZIP]);
    expect(said()).toEqual([["2 drivers are added."]]);
    expect(rows(page).slice(0, 2)).toHaveLength(2);
    expect(inWindow(page, "h2")).toBe("1 driver was left out");
    expect(inWindow(page, ".nb-row")).toBe("disk.inf Nobody has signed it, and Windows takes no such driver.");
    await page.press("Close");
    expect(opened(page)).toBe(false);
  });

  it("say why nothing in a file can be used", async () => {
    const page = await open([NETKVM], { "POST /drivers": refuse(422, "There is no driver in this.") });
    await page.press("Add drivers");
    const input = page.app.get<HTMLInputElement>("dialog input[type=file]");
    Object.defineProperty(input.element, "files", { value: [ZIP] });
    await input.trigger("change");
    await page.press("Add them");
    await settled();
    expect(inWindow(page, "[role=alert]")).toBe("There is no driver in this.");
  });

  it("are not sent any further once somebody cancels", async () => {
    const page = await open([NETKVM], { "POST /drivers": () => new Promise(() => undefined) });
    await page.press("Add drivers");
    await page.app.get("dialog").trigger("drop", holds(ZIP));
    await page.press("Add them");
    expect(inWindow(page, "[role=status]")).toBe("8 bytes on the way. It is over once this window closes.");
    await page.app.get("dialog").trigger("drop", holds(new File(["another"], "another.zip")));
    expect(inWindow(page, ".nb-drop b")).toBe("virtio.zip");
    await page.press("Cancel");
    expect(opened(page)).toBe(false);
  });

  it("are removed once somebody has read what comes of it", async () => {
    const page = await open([NETKVM], { "DELETE /drivers/red-hat-inc-netkvm": undefined });
    await page.app.get("main .nb-row button").trigger("click");
    expect(inWindow(page, "h2")).toBe("Remove Red Hat VirtIO Ethernet Adapter?");
    page.server.answers[ALL] = { items: [] };
    await page.app.get("dialog .btn-danger").trigger("click");
    await settled();
    expect(opened(page)).toBe(false);
    expect(said()).toEqual([["Red Hat VirtIO Ethernet Adapter is removed."]]);
    expect(rows(page)).toEqual([]);
  });

  it("are only looked at by viewers", async () => {
    const page = await open([NETKVM], { "GET /auth": signedIn({ role: "viewer" }) });
    expect(page.app.findAll("main button:not([aria-pressed])")).toEqual([]);
  });
});
