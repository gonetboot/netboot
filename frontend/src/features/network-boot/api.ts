// SPDX-License-Identifier: Apache-2.0

import { call } from "@/api/http";
import type { DhcpMode, Service } from "@/api/types";

// How a machine finds this server when it asks to boot. It is for admins.

export interface NetworkBootSettings {
  tftp_enabled: "true" | "false";
  tftp_addr: string; // nothing for the port that machines ask on, as for the other two
  dhcp_mode: DhcpMode;
  dhcp_addr: string;
  dhcp_proxy_addr: string;
  dhcp_server_ip: string; // nothing for the address that it finds by itself
  media_allowed_cidrs: string; // with commas between them, and nothing for everybody
}

// Listener is TFTP or DHCP.
export interface Listener extends Service {
  since: string | null;
  addresses: string[]; // that it listens at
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
