// SPDX-License-Identifier: Apache-2.0

import { call } from "@/api/http";
import type { DhcpMode, Service } from "@/api/types";
import { notRunning, type Failed } from "@/utils/running";

// How a machine finds this server when it asks to boot. It is for admins.

export interface NetworkBootSettings {
  http_addr: string; // nothing for the port of these pages
  pages_url: string; // where a browser is sent that opens that port, or nothing for nowhere
  tftp_enabled: "true" | "false";
  tftp_addr: string; // nothing for the port that machines ask on, as for the two of DHCP
  dhcp_mode: DhcpMode;
  dhcp_addr: string;
  dhcp_proxy_addr: string;
  dhcp_server_ip: string; // nothing for the address that it finds by itself
  media_allowed_cidrs: string; // with commas between them, and nothing for everybody
}

// Listener is TFTP or DHCP, or HTTP where machines have that for themselves.
export interface Listener extends Service {
  since: string | null;
  addresses: string[]; // that it listens at
}

export interface NetworkBoot {
  settings: NetworkBootSettings;
  address: string; // that it finds by itself, or nothing where it cannot tell
  url: string; // where machines are sent, by all of the settings
  gives_out: boolean; // there is a network with addresses for machines that have none
  http: Listener;
  tftp: Listener;
  dhcp: Listener;
}

// notForMachines is what they ask for and do not get. HTTPS is in an answer as well, and only for these pages.
export const notForMachines = ({ http, tftp, dhcp }: NetworkBoot): Failed[] => notRunning({ http, tftp, dhcp });

export const getNetworkBoot = (): Promise<NetworkBoot> => call("GET", "/settings/network-boot");
export const changeNetworkBoot = (changes: Partial<NetworkBootSettings>): Promise<NetworkBoot> =>
  call("PATCH", "/settings/network-boot", changes);
