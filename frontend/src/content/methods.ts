// SPDX-License-Identifier: Apache-2.0

// How a machine is handed what it boots, with what that is for.
export type Method = "linux" | "wimboot" | "iso" | "ipxe";

export const METHODS: Record<Method, { name: string; says: string }> = {
  linux: { name: "Kernel and initrd", says: "Every Linux installer." },
  wimboot: { name: "Windows PE", says: "Windows, and tools built on Windows PE." },
  iso: { name: "ISO image", says: "Read over the network, like a disc in a drive. For rescue and firmware images." },
  ipxe: { name: "iPXE script", says: "Your own, for what the others cannot say." },
};

// The processors that something can be made for.
export const ARCHES = ["x86_64", "aarch64", "i386", "arm"] as const;
export type Arch = (typeof ARCHES)[number];
