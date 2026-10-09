// SPDX-License-Identifier: Apache-2.0

import type { GroupInFull, GroupRequest } from "@/features/groups/api";

// GroupDraft is a group as it is written in the fields of a form.
export interface GroupDraft extends Omit<Required<GroupRequest>, "boot_entry_id" | "template_id" | "paused"> {
  boot_entry_id: number; // 0 where each machine decides for itself
  template_id: number; // 0 where the boot entry says that
  boots: boolean; // from the network, as its machines may unless it is paused
}

export const draftOf = (group: GroupInFull): GroupDraft => ({
  name: group.name,
  description: group.description,
  boot_entry_id: group.boot_entry?.id ?? 0,
  template_id: group.template?.id ?? 0,
  cmdline: group.cmdline,
  variables: group.variables,
  boots: !group.paused,
});

// requestOf is what the server is told of a draft, or of what was changed in one.
export function requestOf({ boot_entry_id, template_id, boots, ...same }: Partial<GroupDraft>): GroupRequest {
  const request: GroupRequest = { ...same };
  if (boot_entry_id !== undefined) request.boot_entry_id = boot_entry_id || null;
  if (template_id !== undefined) request.template_id = template_id || null;
  if (boots !== undefined) request.paused = !boots;
  return request;
}
