// SPDX-License-Identifier: Apache-2.0

import { call } from "@/api/http";

// How a machine finds this server when it asks to boot. It is for admins.

export type Mode = "off" | "proxy" | "server"; // not at all, beside another DHCP server, or in place of one

export interface NetworkBootSettings {
  tftp_enabled: "true" | "false";
  tftp_addr: string; // nothing for the port that machines ask on, as for the other two
  dhcp_mode: Mode;
  dhcp_addr: string;
  dhcp_proxy_addr: string;
  dhcp_server_ip: string; // nothing for the address that it finds by itself
  media_allowed_cidrs: string; // with commas between them, and nothing for everybody
}

// Listener is TFTP or DHCP as it is in truth, whatever the settings say.
export interface Listener {
  status: "off" | "starting" | "listening" | "failed";
  since: string | null;
  addresses: string[]; // that it listens at
  why: string; // it does not run although it is meant to, in words
}

export interface NetworkBoot {
  settings: NetworkBootSettings;
  fixed: Partial<Record<keyof NetworkBootSettings, string>>; // by which variable, for those that are set where it starts
  address: string; // that it finds by itself, or nothing where it cannot tell
  gives_out: boolean; // there is a network with addresses for machines that have none
  tftp: Listener;
  dhcp: Listener;
}

export const getNetworkBoot = (): Promise<NetworkBoot> => call("GET", "/settings/network-boot");
export const changeNetworkBoot = (changes: Partial<NetworkBootSettings>): Promise<NetworkBoot> =>
  call("PATCH", "/settings/network-boot", changes);

// tryAgain has whatever is meant to run and does not begin once more.
export const tryAgain = (): Promise<NetworkBoot> => call("POST", "/settings/network-boot");
