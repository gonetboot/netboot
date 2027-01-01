// SPDX-License-Identifier: Apache-2.0

import icons from "bootstrap-icons/font/bootstrap-icons.json";
import { describe, expect, it, vi } from "vitest";

import { openApp, settled, type Opened } from "@/__tests__/app";
import { refuse, signedIn, type Answer } from "@/__tests__/server";
import type { Listener, NetworkBoot, NetworkBootSettings } from "@/features/network-boot/api";
import { useToastsStore } from "@/stores/toasts";

const OFF: Listener = { status: "off", since: null, addresses: [], why: "" };
const at = (...addresses: string[]): Listener => ({ ...OFF, status: "listening", addresses });
const failed = (why: string): Listener => ({ ...OFF, status: "failed", why });

const SETTINGS: NetworkBootSettings = {
  http_addr: "",
  pages_url: "",
  tftp_enabled: "true",
  tftp_addr: "",
  dhcp_mode: "off",
  dhcp_addr: "",
  dhcp_proxy_addr: "",
  dhcp_server_ip: "",
  media_allowed_cidrs: "",
};
function boot(settings: Partial<NetworkBootSettings> = {}, more: Partial<NetworkBoot> = {}): NetworkBoot {
  const all = { ...SETTINGS, ...settings };
  const dhcp = all.dhcp_mode === "off" ? OFF : at("0.0.0.0:67");
  const url = "http://10.20.0.5:8080";
  return { settings: all, address: "10.20.0.5", url, gives_out: true, http: OFF, tftp: at("[::]:69"), dhcp, ...more };
}

const ASK = "GET /settings/network-boot";
const CHANGE = "PATCH /settings/network-boot";
const AGAIN = "POST /settings/network-boot";
const open = (now: NetworkBoot = boot(), more: Record<string, Answer> = {}): Promise<Opened> =>
  openApp("/settings/network-boot", { "GET /auth": signedIn(), [ASK]: now, ...more });

const plain = (words: string): string => words.replace(/\s+/g, " ").trim();
const said = (): string[] => useToastsStore().items.map(({ words, more }) => (more ? `${words} ${more}` : words));
const note = (page: Opened): string => page.app.get(".nb-tile-head > span").text();
const pick = (page: Opened, mode: string): Promise<void> => page.app.get(`input[value=${mode}]`).setValue();
const fold = (page: Opened): HTMLDetailsElement => page.app.get<HTMLDetailsElement>("details").element;
const help = (page: Opened, field: string): string =>
  plain(page.field(field).parentElement!.querySelector(".form-text")!.textContent);
const need = (page: Opened): string[] => page.app.findAll(".nb-need :is(h2, p)").map((line) => plain(line.text()));

const flip = async (page: Opened, what: string): Promise<void> => {
  page.app
    .findAll(".form-switch")
    .find((one) => one.text().startsWith(what))!
    .get("input")
    .element.click();
  await settled();
};

// save presses Save with the server saving it, and the page reading that again.
async function save(page: Opened, now: NetworkBoot): Promise<void> {
  page.server.answers[CHANGE] = now;
  page.server.answers[ASK] = now;
  await page.press("Save");
}

describe("how machines find the server", () => {
  it("is shown with who tells a machine what", async () => {
    const page = await open(boot({ dhcp_mode: "server" }));
    expect(page.app.get("h1").text()).toBe("Network boot");
    expect(page.app.get<HTMLInputElement>("input[value=server]").element.checked).toBe(true);
    const tells = page.app.findAll(".nb-poster").map((mode) => mode.findAll("svg text").map((one) => one.text()));
    expect(tells.map((words) => words.filter((word) => word.length > 1))).toEqual([
      ["Your DHCP", "address, where", "Netboot", "files"],
      ["Your DHCP", "address", "Netboot", "where, files"],
      ["Netboot", "address,", "where, files"],
    ]);
    const letters = tells.flat().filter((word) => word.length === 1);
    expect(new Set(letters.map((letter) => letter.codePointAt(0)))).toEqual(
      new Set([icons.router, icons["hdd-network"], icons["hdd-stack"]]),
    );
    expect(page.field("Its address").placeholder, "which it finds by itself").toBe("10.20.0.5");
    expect(help(page, "Its address")).toContain("Machines come back to http://10.20.0.5:8080 now.");
    expect(fold(page).open).toBe(false);
  });

  it.each([
    [OFF, "Off now"],
    [{ ...OFF, status: "starting" } satisfies Listener, "Starting"],
    [failed("It could not start."), "Not running"],
    [at("0.0.0.0:67"), "Running, on port 67"],
    [at("0.0.0.0:67", "0.0.0.0:4011"), "Running, on ports 67 and 4011"],
    [at("10.20.0.5:67", "0.0.0.0:4011"), "Running, on 10.20.0.5:67 and port 4011"],
  ])("says what is so, and not what the settings say: %j", async (dhcp, words) => {
    expect(note(await open(boot({ dhcp_mode: "proxy" }, { dhcp })))).toBe(words);
  });
});

describe("a change to it", () => {
  it("can be to every field, and is saved with the others", async () => {
    const page = await open();
    const written = {
      dhcp_server_ip: "10.20.0.5",
      media_allowed_cidrs: "10.20.0.0/16",
      tftp_addr: ":1069",
      dhcp_addr: ":1067",
      dhcp_proxy_addr: ":14011",
    };
    await page.fill("Its address", written.dhcp_server_ip);
    await page.fill("Addresses allowed to fetch boot files", written.media_allowed_cidrs);
    await page.fill("TFTP", written.tftp_addr);
    await page.fill("DHCP", written.dhcp_addr);
    await page.fill("Boot server requests", written.dhcp_proxy_addr);
    expect(page.app.get(".nb-save p").text()).toBe("You changed 5 things");
    await save(page, boot(written));
    expect(page.server.asked).toHaveBeenCalledWith(CHANGE, written);
  });

  it("is refused at the field that is wrong", async () => {
    const page = await open();
    await page.fill("Its address", "boot");
    await page.app.get("[role=switch]").setValue(false);
    const wrong = "This is not an address that machines can reach, such as 10.20.0.5.";
    page.server.answers[CHANGE] = refuse(422, wrong, { fields: { dhcp_server_ip: wrong } });
    await page.press("Save");
    expect(page.server.asked).toHaveBeenCalledWith(CHANGE, { dhcp_server_ip: "boot", tftp_enabled: "false" });
    expect(document.activeElement).toBe(page.field("Its address"));
    expect(page.app.get(".invalid-feedback").text()).toBe(wrong);
    await page.fill("Its address", "10.20.0.5");
    await page.app.get("[role=switch]").setValue(true);
    await save(page, boot({ dhcp_server_ip: "10.20.0.5" }));
    expect(page.server.asked).toHaveBeenCalledWith(CHANGE, { dhcp_server_ip: "10.20.0.5" });
    expect(said()).toEqual(["Saved."]);
  });

  it("of where they listen brings what is wrong there into sight", async () => {
    const page = await open();
    await page.fill("Addresses allowed to fetch boot files", "10.20.0.0/16");
    const wrong = "This is the port of DHCP too. Each of them needs its own.";
    page.server.answers[CHANGE] = refuse(422, wrong, { fields: { tftp_addr: wrong } });
    expect(fold(page).open).toBe(false);
    await page.press("Save");
    expect(fold(page).open).toBe(true);
    expect(document.activeElement).toBe(page.field("TFTP"));
  });

  it("is not lost by going elsewhere", async () => {
    const page = await open();
    await page.fill("Its address", "10.20.0.5");
    void page.router.push("/settings/general");
    await settled();
    expect(page.app.get("dialog h2").text()).toBe("Leave without saving?");
    expect(page.app.get("dialog").text()).toContain("You changed the settings, and that is not saved.");
    await page.press("Cancel");
    expect(page.at()).toBe("/settings/network-boot");
  });
});

describe("answering DHCP", () => {
  it("is asked about before it starts, because all machines hear of it", async () => {
    const page = await open();
    await pick(page, "proxy");
    await page.press("Save");
    expect(page.app.get("dialog h2").text()).toBe("Start answering DHCP?");
    expect(page.app.get("dialog").text()).toContain("Your DHCP server goes on as it is");
    expect(document.activeElement?.textContent).toBe("Cancel");
    await page.press("Cancel");
    expect(page.server.asked).not.toHaveBeenCalledWith(CHANGE, expect.anything());
    expect(page.app.find("dialog").exists()).toBe(false);
    expect(page.app.get(".nb-save p").text(), "it is still to be saved").toBe("You changed 1 thing");
    expect(said()).toEqual([]);

    await page.press("Save");
    page.server.answers[CHANGE] = page.server.answers[ASK] = boot({ dhcp_mode: "proxy" });
    await page.press("Start answering");
    expect(page.server.asked).toHaveBeenCalledWith(CHANGE, { dhcp_mode: "proxy" });
    expect(page.app.find("dialog").exists()).toBe(false);
    expect([said(), note(page)]).toEqual([["Saved."], "Running, on port 67"]);
  });

  it("says that a second server that gives out addresses is in the way", async () => {
    const page = await open(boot({ dhcp_mode: "proxy" }, { gives_out: false }));
    expect(page.app.find(".alert").exists()).toBe(false);
    await pick(page, "server");
    expect(plain(page.app.get(".alert p").text())).toBe(
      "No network has a range to give out yet, so only a machine with an address of its own is given one.",
    );
    expect(page.app.get(".alert a").attributes("href")).toBe("/networks");
    await page.press("Save");
    expect(page.app.get("dialog h2").text()).toBe("Start giving out addresses?");
    expect(plain(page.app.get("dialog .nb-disc-bad + div").text())).toBe(
      "Another DHCP server there gets in its wayTurn that off first, or two machines can be given one address.",
    );
    await page.app.get("dialog").trigger("cancel");
    expect(page.app.find("dialog").exists()).toBe(false);
  });

  it.each(["proxy", "off"] as const)("is not asked about where fewer hear of it: %s", async (dhcp_mode) => {
    const page = await open(boot({ dhcp_mode: "server" }));
    expect(page.app.find(".alert").exists(), "a network gives addresses out").toBe(false);
    await pick(page, dhcp_mode);
    await save(page, boot({ dhcp_mode }));
    expect(page.server.asked).toHaveBeenCalledWith(CHANGE, { dhcp_mode });
    expect(said()).toEqual(["Saved."]);
  });
});

describe("what does not run", () => {
  const TAKEN = "Something else on this server already uses port 69. Stop the other program, or choose another port.";
  const STILL = "Machines that boot by HTTP still start, and what is installing carries on.";

  it("says why, and can be tried again", async () => {
    const page = await open(boot({}, { tftp: failed(TAKEN) }));
    expect(need(page)).toEqual(["TFTP is not running", `${TAKEN} ${STILL}`]);
    expect(page.app.get(".nb-need a").attributes("href")).toBe("/settings/logs");
    expect(fold(page).open, "where it can be given another port").toBe(true);

    page.server.answers[AGAIN] = refuse(500, "The database does not answer.");
    await page.press("Try again");
    page.server.answers[AGAIN] = boot({}, { tftp: failed(TAKEN) });
    await page.press("Try again");
    page.server.answers[AGAIN] = page.server.answers[ASK] = boot();
    await page.press("Try again");
    expect(said()).toEqual([
      "That did not work. The database does not answer.",
      `TFTP is still not running. ${TAKEN}`,
      "TFTP is running.",
    ]);
    expect(page.app.find(".nb-need").exists()).toBe(false);
  });

  it("can be all of them", async () => {
    const may = (port: number): Listener => failed(`Netboot is not allowed to listen on port ${port}.`);
    const page = await open(
      boot({ dhcp_mode: "proxy", http_addr: ":80" }, { http: may(80), tftp: may(69), dhcp: may(67) }),
    );
    expect(need(page)).toEqual([
      "HTTP for machines, TFTP and DHCP are not running",
      "HTTP for machines: Netboot is not allowed to listen on port 80. Until it runs, no machine gets further than its bootloader. These pages have a port of their own.",
      `TFTP: Netboot is not allowed to listen on port 69. ${STILL}`,
      "DHCP: Netboot is not allowed to listen on port 67. Until it runs, this server tells no machine where to boot.",
    ]);
  });

  it("comes into sight when a change is what stops it", async () => {
    const scroll = vi.spyOn(window, "scrollTo");
    const page = await open();
    await page.fill("Its address", "10.20.0.5");
    scroll.mockClear();
    await save(page, boot({ dhcp_server_ip: "10.20.0.5" }));
    expect(scroll).not.toHaveBeenCalled();
    await page.fill("TFTP", "10.20.0.5:69");
    await save(page, boot({ dhcp_server_ip: "10.20.0.5", tftp_addr: "10.20.0.5:69" }, { tftp: failed(TAKEN) }));
    expect(scroll).toHaveBeenCalledWith({ top: 0 });
    expect(need(page)[0]).toBe("TFTP is not running");
  });
});

describe("where they listen", () => {
  it("is folded away until somebody opens it, and stays the way they leave it", async () => {
    const page = await open();
    for (const now of [true, false]) {
      const turned = new Promise((resolve) => fold(page).addEventListener("toggle", resolve, { once: true }));
      page.app.get<HTMLElement>("summary").element.click();
      await turned;
      await settled();
      expect(fold(page).open).toBe(now);
    }
    await page.fill("Its address", "10.20.0.5");
    await save(page, boot({ dhcp_server_ip: "10.20.0.5" }));
    expect(fold(page).open).toBe(false);
  });

  it("is there to be seen once somebody has said another place", async () => {
    expect(fold(await open(boot({ tftp_addr: ":1069" }))).open).toBe(true);
  });

  it("can be a port that machines have for themselves", async () => {
    const page = await open();
    await page.fill("HTTP for machines", "8081");
    await save(page, boot({ http_addr: ":8081" }, { http: at("[::]:8081"), url: "http://10.20.0.5:8081" }));
    expect(page.server.asked).toHaveBeenCalledWith(CHANGE, { http_addr: "8081" });
    expect(page.field("HTTP for machines").value).toBe(":8081");
    expect(help(page, "Its address")).toContain("Machines come back to http://10.20.0.5:8081 now.");
  });

  it("sends browsers from that port to where these pages are open", async () => {
    const page = await open();
    expect(page.app.text(), "which there is no port to come from").not.toContain("Send browsers");
    await page.fill("HTTP for machines", "80");
    await flip(page, "Send browsers to http://localhost:3000");
    await save(page, boot({ http_addr: ":80", pages_url: "http://localhost:3000" }));
    expect(page.server.asked).toHaveBeenCalledWith(CHANGE, { http_addr: "80", pages_url: "http://localhost:3000" });
  });

  it("goes on sending them to where somebody has said, until it is turned off", async () => {
    const page = await open(boot({ http_addr: ":80", pages_url: "https://netboot.example.com" }));
    await flip(page, "Send browsers to https://netboot.example.com");
    await save(page, boot({ http_addr: ":80" }));
    expect(page.server.asked).toHaveBeenCalledWith(CHANGE, { pages_url: "" });
  });

  it("does not name an address when this server cannot tell its own", async () => {
    expect(help(await open(boot({}, { address: "", url: "" })), "Its address")).toBe(
      "What machines are told to come back to. Empty: the one its default route leaves from.",
    );
  });

  it("says that DHCP hears only relays at one address", async () => {
    const page = await open();
    const says = (): string => help(page, "DHCP");
    for (const everywhere of ["", "1067", ":1067", "0.0.0.0:1067"]) {
      await page.fill("DHCP", everywhere);
      expect(says(), everywhere).toBe("Machines ask on port 67.");
    }
    await page.fill("DHCP", " 10.20.0.5:67");
    expect(says()).toBe(
      "With an address in front it hears only what a relay sends there. Machines ask everybody, on port 67.",
    );
  });
});
