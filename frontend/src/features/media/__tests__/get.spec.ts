// SPDX-License-Identifier: Apache-2.0

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { settled, type Opened } from "@/__tests__/app";
import { refuse } from "@/__tests__/server";
import type { SystemInFull } from "@/features/media/api";
import {
  ALL,
  choose,
  comingOf,
  DEBIAN,
  failedOf,
  inWindow,
  MEMTEST,
  open,
  opened,
  pressOn,
  read,
  said,
  systemOf,
  tile,
  wrong,
} from "@/features/media/__tests__/systems";

beforeEach(() => {
  vi.useFakeTimers({ now: new Date(2000, 11, 23, 14, 32), toFake: ["Date", "setTimeout", "clearTimeout"] });
});
afterEach(() => vi.useRealTimers());

const ADD = "POST /media";
const IMAGE = "PUT /media/1/image";
const ISO = new File(["an image"], "server-2025-x64.iso");

const cards = (page: Opened, label: string): string[] =>
  page.app
    .findAll("dialog fieldset fieldset")
    .filter((one) => one.get("legend").text() === label)
    .flatMap((one) => one.findAll("label").map(read));
const chosen = (page: Opened): string[] =>
  page.app
    .findAll("dialog label:has(input[type=radio])")
    .filter((one) => one.get<HTMLInputElement>("input").element.checked)
    .map((one) => one.get("b").text());
const pick = async (page: Opened, value: string): Promise<void> => {
  await page.app.get(`dialog input[value="${value}"]`).setValue();
  await settled();
};
const off = (page: Opened): boolean => page.app.get("dialog footer [type=submit]").attributes("disabled") !== undefined;
const take = async (page: Opened, ...files: File[]): Promise<void> => {
  const input = page.app.get("dialog input[type=file]");
  Object.defineProperty(input.element, "files", { value: files, configurable: true });
  await input.trigger("change");
};
const holds = (...files: File[]): object => ({
  dataTransfer: { types: files.length ? ["Files"] : ["text/plain"], files },
});

describe("getting a system", () => {
  it("begins with the newest version, for most machines and from its mirror", async () => {
    const page = await open([]);
    await pressOn(page, "Get Debian");
    expect(inWindow(page, "h2")).toBe("Get Debian");
    expect(cards(page, "Version")).toEqual([
      "13 Trixie Until Jun 2004",
      "12 Bookworm Until Jun 2002",
      "11 Bullseye Ended Aug 2000",
    ]);
    expect(cards(page, "Architecture")).toEqual(["x86_64", "aarch64"]);
    expect(cards(page, "Where it comes from")).toEqual([
      "Its mirror deb.debian.org",
      "I upload it An image on this computer",
      "An address This server fetches it",
      "This server 2 images are there",
    ]);
    expect(chosen(page)).toEqual(["13", "x86_64", "Its mirror"]);
    expect(inWindow(page, ".nb-look")).toBe(
      "Debian 13 53 MB from deb.debian.org. Its answer file, debian-preseed, is ready for it.",
    );

    page.server.answers[ADD] = comingOf(1, "Debian 13");
    page.server.answers[ALL] = { items: [comingOf(1, "Debian 13")] };
    await page.press("Get it");
    expect(page.server.asked).toHaveBeenCalledWith(ADD, {
      system: "debian",
      version: "13",
      arch: "x86_64",
      name: "",
      icon: "other",
      source: "mirror",
    });
    expect(said()).toEqual([["Debian 13 is on its way.", "It goes on when you leave this page."]]);
    expect(opened(page)).toBe(false);
    expect(tile(page, "Debian 13").classes()).toContain("nb-now");
  });

  it("says of the version when its end of life is, and warns of one that is past it", async () => {
    const page = await open([]);
    await pressOn(page, "Get Debian");
    const help = (): string => read(page.app.get("dialog fieldset fieldset"));
    expect(help()).toContain("Debian 13 goes end of life on June 30, 2004.");
    expect(page.app.find("dialog .alert").exists()).toBe(false);
    await pick(page, "11");
    expect(help()).not.toContain("end of life");
    expect(inWindow(page, ".alert-warning")).toBe(
      "Debian 11 went end of life on August 31, and gets no more free updates.",
    );
    await page.press("Cancel");
    await pressOn(page, "Get Arch Linux");
    expect(inWindow(page, "form"), "this one is always the newest").not.toContain("end of life");
  });

  it("does not begin with a version that is past its end of life", async () => {
    const page = await open([DEBIAN, systemOf(2, "Debian 12", { version: "12" })]);
    await pressOn(page, "Get Debian");
    expect(chosen(page)[0]).toBe("13");
    expect(off(page), "which is here already, like the other one").toBe(true);
  });

  it("goes along with what there is of a version", async () => {
    const page = await open([]);
    await pressOn(page, "Get Debian");
    await pick(page, "aarch64");
    await pick(page, "12");
    expect(inWindow(page, ".nb-look")).toBe(
      "Debian 12 (aarch64) It comes from deb.debian.org. There is no answer file for it here, so its installer asks its questions on the screen.",
    );
    await pick(page, "11");
    expect(chosen(page), "it is not made for these machines, and no mirror has it").toEqual([
      "11",
      "x86_64",
      "I upload it",
    ]);
    expect(inWindow(page, ".nb-look")).toBe("Debian 11 Its answer file, debian-preseed, is ready for it.");
    await page.press("Cancel");
    expect(opened(page)).toBe(false);
  });

  it("asks for no version where there is only one", async () => {
    const page = await open([]);
    await pressOn(page, "Get Arch Linux");
    expect(cards(page, "Version")).toEqual([]);
    expect(inWindow(page, ".nb-look")).toContain("Arch Linux 190 MB from geo.mirror.pkgbuild.com.");
  });

  it("begins with one that is not here yet, and says of the others that they are", async () => {
    const page = await open([DEBIAN, comingOf(3, "Arch Linux", { system: "arch", version: "rolling" })]);
    await pressOn(page, "Get Debian");
    expect(chosen(page)[0]).toBe("12");
    expect(cards(page, "Version")[0]).toBe("13 Trixie, here already Until Jun 2004");
    expect(off(page)).toBe(false);
    await pick(page, "13");
    expect(off(page)).toBe(true);
    expect(inWindow(page, ".form-text")).toBe("Debian 13 is here already. The ⋯ on its tile gets it again.");
    await pick(page, "aarch64");
    expect(off(page), "for other machines it is not").toBe(false);
    await page.press("Cancel");
    await pressOn(page, "Get Arch Linux");
    expect(cards(page, "Version")).toEqual(["Rolling On its way"]);
    expect(inWindow(page, ".form-text")).toBe("Arch Linux is on its way already.");
  });

  it("takes an address, and says at the field what is wrong with it", async () => {
    const page = await open([]);
    await pressOn(page, "Get Windows Server");
    await pick(page, "address");
    expect(off(page)).toBe(true);
    await page.fill("Address of the image", " files.example.net/a.iso ");
    const why = "This has to begin with http:// or https://.";
    page.server.answers[ADD] = refuse(422, `from: ${why}`, { fields: { from: why } });
    await page.press("Get it");
    expect(page.server.asked).toHaveBeenCalledWith(
      ADD,
      expect.objectContaining({ source: "address", from: "files.example.net/a.iso" }),
    );
    expect([wrong(page), page.app.find("dialog [role=alert]").exists()]).toEqual([[why], false]);
    expect(document.activeElement).toBe(page.field("Address of the image"));
  });

  it("says over the fields what is wrong with none of them", async () => {
    const page = await open([], { [ADD]: refuse(507, "The disk is full.") });
    await pressOn(page, "Get Debian");
    await page.press("Get it");
    expect(inWindow(page, "[role=alert]")).toBe("The disk is full.");
    expect(off(page)).toBe(false);
  });

  it("takes an image that lies on the server", async () => {
    const page = await open([], { [ADD]: comingOf(1, "Windows Server 2025") });
    await pressOn(page, "Get Windows Server");
    await pick(page, "server");
    expect(cards(page, "Images on this server")).toEqual([
      "server-2025-x64.iso 5.6 GB, put there yesterday",
      "firmware-2000-11.iso 412 MB, put there Nov 28",
    ]);
    expect(chosen(page)).toContain("server-2025-x64.iso");
    await pick(page, "firmware-2000-11.iso");
    await page.press("Get it");
    expect(page.server.asked).toHaveBeenCalledWith(
      ADD,
      expect.objectContaining({ source: "server", from: "firmware-2000-11.iso" }),
    );
  });

  it("says where to put an image on the server, and sees it when it is there", async () => {
    const page = await open([], { "GET /media/images": refuse(500, "The folder can’t be read.") });
    await pressOn(page, "Get Windows Server");
    await pick(page, "server");
    expect(inWindow(page, ".alert")).toBe("The folder can’t be read.");
    const later = async (items: object[]): Promise<void> => {
      page.server.answers["GET /media/images"] = { folder: "/data/iso", items };
      vi.advanceTimersByTime(5000);
      await settled();
    };
    await later([]);
    expect(inWindow(page, ".alert")).toBe(
      "There is none yet. Put one into /data/iso on the server, and it can be chosen here.",
    );
    expect([off(page), cards(page, "Where it comes from").at(-1)]).toEqual([true, "This server An image put there"]);
    await later([{ name: "a.iso", bytes: 5e9, at: "2000-12-23T14:31:50" }]);
    expect(cards(page, "Images on this server")).toEqual(["a.iso 5 GB, put there just now"]);
    expect(off(page)).toBe(false);
  });

  it("takes whatever boots, once somebody says what it is", async () => {
    const page = await open([]);
    await pressOn(page, "Get Something else");
    expect(document.activeElement).toBe(page.field("What it is"));
    expect(inWindow(page, ".nb-look")).toBe(
      "Something else It has no answer file of ours, so its installer asks its questions on the screen.",
    );
    await page.fill("What it is", "GhostBSD");
    expect(inWindow(page, ".nb-look b")).toBe("GhostBSD");
    await page.fill("Version", "25.01");
    await pick(page, "aarch64");
    await pick(page, "rescue");
    await pick(page, "address");
    await page.fill("Address of the image", "https://files.example.net/ghostbsd.iso");
    expect(inWindow(page, ".nb-look b")).toBe("GhostBSD 25.01 (aarch64)");
    const fields = { name: "This is taken.", version: "This is too long.", arch: "This cannot boot." };
    page.server.answers[ADD] = refuse(422, "no", { fields });
    await page.press("Get it");
    expect(page.server.asked).toHaveBeenCalledWith(ADD, {
      system: "other",
      name: "GhostBSD",
      version: "25.01",
      arch: "aarch64",
      icon: "rescue",
      source: "address",
      from: "https://files.example.net/ghostbsd.iso",
    });
    expect(wrong(page)).toEqual(Object.values(fields));
  });
});

describe("uploading an image", () => {
  // begin opens the window, chooses the image and sends it, which takes until the test says that it is there.
  async function begin(systems: SystemInFull[] = []): Promise<{ page: Opened; there: () => Promise<void> }> {
    const { promise, resolve } = Promise.withResolvers<void>();
    const coming = comingOf(1, "Windows Server 2025", { source: "upload", from: ISO.name, system: "windows-server" });
    const page = await open(systems, { [ADD]: coming, [IMAGE]: () => promise });
    await page.press("Upload an image");
    await take(page, ISO);
    page.server.answers[ALL] = { items: [coming, ...systems] };
    await page.press("Get it");
    return {
      page,
      there: async () => {
        resolve();
        await settled();
      },
    };
  }

  it("asks which system it is of, and shows how far it is until all of it is there", async () => {
    const { page, there } = await begin();
    expect(page.server.asked).toHaveBeenCalledWith(ADD, {
      system: "windows-server",
      version: "2025",
      arch: "x86_64",
      name: "",
      icon: "other",
      source: "upload",
      from: ISO.name,
      bytes: ISO.size,
    });
    expect(page.server.asked).toHaveBeenCalledWith(IMAGE, ISO);
    expect(inWindow(page, ".nb-soft")).toBe("server-2025-x64.iso Sent It has just begun");
    expect([off(page), page.app.get<HTMLFieldSetElement>("dialog fieldset").element.disabled]).toEqual([true, true]);
    const now = { came: 3.4e9, all: 5.6e9, seconds_left: 120, source: "upload", from: ISO.name } as const;
    page.server.answers[ALL] = { items: [comingOf(1, "Windows Server 2025", now)] };
    vi.advanceTimersByTime(1500);
    await settled();
    expect(inWindow(page, ".nb-soft")).toBe("server-2025-x64.iso Sent 3.4 of 5.6 GB, about 2 minutes left");
    expect(tile(page, "Windows Server 2025").get(".form-text").text()).toBe(
      "Keep this tab open until it is all there.",
    );
    await there();
    expect(said()[0]![0]).toBe("All of server-2025-x64.iso is there.");
    expect(opened(page)).toBe(false);
    expect(tile(page, "Windows Server 2025").find(".form-text").exists()).toBe(false);
  });

  it("goes on when its window is closed", async () => {
    const { page, there } = await begin();
    await page.app.get("dialog .nb-close").trigger("click");
    await pressOn(page, "Get Debian");
    await there();
    expect(said()).toHaveLength(1);
    expect(inWindow(page, "h2"), "the end of that closes no other window").toBe("Get Debian");
  });

  it("is stopped by Cancel, which asks first", async () => {
    const { page } = await begin();
    await page.press("Cancel");
    expect(inWindow(page, "h2")).toBe("Stop getting Windows Server 2025?");
    page.server.answers["POST /media/1/cancel"] = undefined;
    page.server.answers[ALL] = { items: [] };
    await page.press("Stop it");
    expect(said()).toEqual([["Getting Windows Server 2025 is stopped."]]);
    expect(opened(page)).toBe(false);
  });

  it("is of any system that somebody chooses", async () => {
    const page = await open([]);
    await page.press("Upload an image");
    expect(page.app.findAll("dialog .form-text").at(-1)?.text()).toBe(
      "Microsoft has no mirror this server may fetch from, so you bring the image.",
    );
    const which = page.field("Which system it is of") as unknown as HTMLSelectElement;
    expect([...which.options].map(({ text }) => text)).toEqual([
      "Debian",
      "Arch Linux",
      "Windows Server",
      "Something else",
    ]);
    which.value = "debian";
    which.dispatchEvent(new Event("change"));
    await settled();
    expect(chosen(page)).toEqual(["13", "x86_64", "I upload it"]);
    expect(page.app.findAll("dialog .form-text").map(read)).toEqual(["Debian 13 goes end of life on June 30, 2004."]);
    page.server.answers[ADD] = refuse(422, "no", { fields: { bytes: "This is not an image." } });
    await take(page, ISO);
    await page.press("Get it");
    expect(wrong(page)).toEqual(["This is not an image."]);
  });

  it("takes an image that is dropped anywhere on the window", async () => {
    const page = await open([]);
    await pressOn(page, "Get Debian");
    const over = (): boolean => page.app.find("dialog .nb-drop-over").exists();
    const form = page.app.get("dialog");
    await form.trigger("dragover", holds());
    await form.trigger("drop", holds());
    expect(chosen(page).at(-1), "words are left to the field they are for").toBe("Its mirror");
    await form.trigger("dragover", holds(ISO));
    await form.trigger("drop", holds(ISO));
    expect(chosen(page).at(-1)).toBe("I upload it");
    expect(inWindow(page, ".nb-drop")).toBe("server-2025-x64.iso 8 bytes, or choose another one");
    await form.trigger("dragover", holds(ISO));
    expect(over()).toBe(true);
    await form.trigger("dragleave");
    expect(over()).toBe(false);
    await take(page);
    expect(inWindow(page, ".nb-drop"), "whoever chooses none keeps the one that was there").toContain(ISO.name);
  });

  it("takes no other image while one is sent", async () => {
    const { page } = await begin();
    await page.app.get("dialog").trigger("drop", holds(new File(["another"], "another.iso")));
    expect(inWindow(page, ".nb-soft")).toContain(ISO.name);
  });
});

describe("getting a system again", () => {
  it("is done at once from its mirror, and machines go on booting it", async () => {
    const page = await open([DEBIAN], { "POST /media/1/again": { ...DEBIAN, state: "coming" } });
    await choose(page, "Debian 13", "Get it again");
    expect(page.server.asked).toHaveBeenCalledWith("POST /media/1/again", {});
    expect(said()).toEqual([
      ["Debian 13 is on its way.", "Machines go on booting the one that is here until it is done."],
    ]);
  });

  it("asks for the image of one that came from an image", async () => {
    const page = await open([DEBIAN, MEMTEST], { "PUT /media/2/image": () => new Promise(() => undefined) });
    await choose(page, "Memtest86+ 7", "Get it again");
    expect(inWindow(page, "h2")).toBe("Get Memtest86+ 7 again");
    expect(inWindow(page, ".nb-look")).toBe(
      "Memtest86+ 7 Machines go on booting the one that is here until it is done.",
    );
    expect(cards(page, "Where it comes from")).toHaveLength(3);
    const again = { source: "upload", from: ISO.name, by: "alice" } as const;
    const coming = { ...MEMTEST, state: "coming", came: 0, all: 8, again } as const;
    page.server.answers["POST /media/2/again"] = coming;
    page.server.answers[ALL] = { items: [coming, DEBIAN] };
    await page.app.get("dialog").trigger("drop", holds(ISO));
    await page.press("Get it");
    expect(page.server.asked).toHaveBeenCalledWith("POST /media/2/again", {
      source: "upload",
      from: ISO.name,
      bytes: ISO.size,
    });
    expect(inWindow(page, ".nb-soft")).toBe("server-2025-x64.iso Sent 0 of 8 bytes");
    await page.app.get("dialog").trigger("drop", holds(new File(["another"], "another.iso")));
    expect(inWindow(page, ".nb-soft")).toContain(ISO.name);
    await page.press("Cancel");
    expect(inWindow(page, "h2")).toBe("Stop getting Memtest86+ 7?");
  });

  it("offers the mirror again for one that is not here, and says why it is not", async () => {
    const haiku = failedOf(2, "Haiku", { system: "other", source: "upload", from: "haiku.iso" });
    const page = await open([failedOf(1, "Debian 13"), haiku]);
    await page.press("From elsewhere…");
    expect(inWindow(page, "h2")).toBe("Get Debian 13");
    expect(inWindow(page, ".nb-look")).toBe("Debian 13 deb.debian.org does not answer.");
    expect(cards(page, "Where it comes from")[0]).toBe("Its mirror deb.debian.org");
    expect(chosen(page)).toEqual(["I upload it"]);
    await page.press("Cancel");
    expect(opened(page)).toBe(false);
    await page.press("Upload it again…");
    expect(inWindow(page, "h2")).toBe("Get Haiku");
    expect(cards(page, "Where it comes from")[0]).toBe("I upload it An image on this computer");
  });

  it("leaves an address that nobody changed to the server, which may know more of it", async () => {
    const from = "https://files.example.net/a.iso";
    const system = systemOf(1, "Debian 13", { source: "address", from });
    const page = await open([system], { "POST /media/1/again": refuse(409, "It is on its way.") });
    await choose(page, "Debian 13", "Get it again");
    expect(page.field("Address of the image").value).toBe(from);
    await page.press("Get it");
    expect(page.server.asked).toHaveBeenCalledWith("POST /media/1/again", {});
    expect(inWindow(page, "[role=alert]")).toBe("It is on its way.");
    await page.fill("Address of the image", "https://files.example.net/b.iso");
    page.server.answers["POST /media/1/again"] = refuse(422, "no", { fields: { from: "Nobody is there." } });
    await page.press("Get it");
    expect(page.server.asked).toHaveBeenCalledWith("POST /media/1/again", {
      source: "address",
      from: "https://files.example.net/b.iso",
    });
    expect([wrong(page), page.app.find("dialog [role=alert]").exists()]).toEqual([["Nobody is there."], false]);
  });

  it("knows which image of the server it was", async () => {
    const page = await open([systemOf(1, "Firmware", { source: "server", from: "firmware-2000-11.iso" })]);
    await choose(page, "Firmware", "Get it again");
    expect(chosen(page)).toEqual(["This server", "firmware-2000-11.iso"]);
  });
});
