// SPDX-License-Identifier: Apache-2.0

import { mount, type VueWrapper } from "@vue/test-utils";
import { describe, expect, it } from "vitest";
import { nextTick } from "vue";

import AreaField from "@/components/AreaField.vue";
import BaseSegments from "@/components/BaseSegments.vue";
import DiskField from "@/components/DiskField.vue";
import NamesAndValues from "@/components/NamesAndValues.vue";
import PictureChoice from "@/components/PictureChoice.vue";
import SelectField from "@/components/SelectField.vue";
import type { Values } from "@/utils/values";

describe("choosing by picture", () => {
  it("takes one of several, and says what there is to know", async () => {
    const choices = [
      { value: "", name: "Each decides", says: "for itself" },
      { value: "debian", name: "Debian 13" },
    ];
    const choice = mount(PictureChoice, {
      props: { label: "What they boot", choices, modelValue: "", help: "One for all of them." },
      slots: { default: `<template #default="{ choice }"><i :class="'of-' + choice.name.length"></i></template>` },
    });
    expect(choice.get("legend").text()).toBe("What they boot");
    expect(choice.findAll("label").map((one) => one.text())).toEqual(["Each decidesfor itself", "Debian 13"]);
    expect(choice.findAll("label i:first-of-type")[0]!.classes()).toContain("of-12");
    const line = choice.get(`#${choice.attributes("aria-describedby")}`);
    expect(line.text()).toBe("One for all of them.");
    await choice.findAll("input")[1]!.setValue();
    expect(choice.emitted("update:modelValue")).toEqual([["debian"]]);
    await choice.setProps({ wrong: "Debian 13 is gone." });
    expect(choice.get(".invalid-feedback").text()).toBe("Debian 13 is gone.");
  });

  it("cannot be done where the server was started with one", () => {
    const choices = [{ value: "off", name: "Off" }];
    const choice = mount(PictureChoice, { props: { label: "DHCP", choices, modelValue: "off", fixed: "DHCP_MODE" } });
    expect(choice.get("input").element.matches(":disabled")).toBe(true);
    expect(choice.get(".form-text").text()).toBe("Set by DHCP_MODE where this server starts.");
  });

  it("is one press away from another way to look at it", async () => {
    const segments = [
      { value: "icons", name: "Icons", icon: "grid" },
      { value: "list", name: "List" },
    ];
    const ways = mount(BaseSegments, { props: { label: "How to show them", segments, modelValue: "icons" } });
    expect(ways.findAll("button").map((one) => one.attributes("aria-pressed"))).toEqual(["true", "false"]);
    await ways.findAll("button")[1]!.trigger("click");
    expect(ways.emitted("update:modelValue")).toEqual([["list"]]);
  });
});

describe("choosing from a list", () => {
  it("has those last that are under a heading", async () => {
    const options = [
      { value: 0, name: "None" },
      { value: 1, name: "rhel-kickstart", under: "For other installers" },
      { value: 2, name: "web-preseed" },
      { value: 3, name: "ubuntu-autoinstall", under: "For other installers" },
    ];
    const field = mount(SelectField, { props: { label: "Answer file", options, modelValue: 0 } });
    expect([...field.get("select").element.children].map((one) => one.textContent)).toEqual([
      "None",
      "web-preseed",
      "rhel-kickstartubuntu-autoinstall",
    ]);
    expect(field.get("optgroup").attributes("label")).toBe("For other installers");
    await field.get("select").setValue(3);
    expect(field.emitted("update:modelValue")).toEqual([[3]]);
    await field.setProps({ options: options.slice(0, 1) });
    expect(field.find("optgroup").exists()).toBe(false);
  });
});

// A form that keeps what it is told, as a page does.
function keep(part: object, values: Values, more: object = {}): { form: VueWrapper; now: () => Values } {
  let now = values;
  const form: VueWrapper = mount(part, {
    attachTo: document.body,
    props: {
      ...more,
      modelValue: values,
      "onUpdate:modelValue": (told: Values) => {
        now = told;
        void form.setProps({ modelValue: told });
      },
    },
  });
  return { form, now: () => now };
}

describe("names and what each is", () => {
  const names = (form: VueWrapper): string[] => form.findAll("input").map((one) => one.element.value);

  it("are changed, added and taken away", async () => {
    const { form, now } = keep(NamesAndValues, { filesystem: "ext4", packages: "htop" }, { label: "Variables" });
    await form.get("textarea").setValue("xfs");
    expect(now()).toEqual({ filesystem: "xfs", packages: "htop" });
    await form.get("input").setValue("root_filesystem");
    expect(now()).toEqual({ root_filesystem: "xfs", packages: "htop" });

    await form.findAll("button").at(-1)!.trigger("click");
    const added = form.findAll("input").at(-1)!;
    expect(document.activeElement).toBe(added.element);
    expect(now()).toEqual({ root_filesystem: "xfs", packages: "htop" });
    await added.setValue(" timezone ");
    await form.findAll("textarea").at(-1)!.setValue("UTC");
    expect(now()).toEqual({ root_filesystem: "xfs", packages: "htop", timezone: "UTC" });

    await form.get("button[aria-label='Take packages away']").trigger("click");
    expect(now()).toEqual({ root_filesystem: "xfs", timezone: "UTC" });
    expect(document.activeElement?.textContent.trim(), "its button is gone").toBe("Add one");
    expect(names(form), "a name has no spaces around it").toEqual(["root_filesystem", "timezone"]);
  });

  it("are left alone where they have a field of their own", async () => {
    const { form, now } = keep(
      NamesAndValues,
      { disk_type: "nvme", filesystem: "ext4" },
      { label: "V", without: ["disk_type"] },
    );
    expect(names(form)).toEqual(["filesystem"]);
    await form.get("textarea").setValue("xfs");
    expect(now()).toEqual({ disk_type: "nvme", filesystem: "xfs" });
  });

  it("do not take the place of one that has a field of its own, nor on the way to a longer name", async () => {
    const { form, now } = keep(NamesAndValues, { disk: "/dev/sda" }, { label: "Variables", without: ["disk"] });
    await form.get("button").trigger("click");
    await form.get("input").setValue("disk");
    expect(now()).toEqual({ disk: "/dev/sda" });
    expect(form.get(".invalid-feedback").text()).toBe("disk has a field of its own on this page.");
    await form.get("input").setValue("disk_scheduler");
    await form.get("textarea").setValue("none");
    expect(now()).toEqual({ disk: "/dev/sda", disk_scheduler: "none" });
    expect(form.find(".invalid-feedback").exists()).toBe(false);
  });

  it("go once they have a field of their own", async () => {
    const { form } = keep(NamesAndValues, { packages: "htop", windows_disk: "1" }, { label: "Variables" });
    await form.setProps({ without: ["windows_disk"] });
    expect(names(form)).toEqual(["packages"]);
  });

  it("come and go as others of them have a field of their own", async () => {
    const values = { disk: "/dev/sda", filesystem: "ext4", windows_disk: "1" };
    const { form, now } = keep(NamesAndValues, values, { label: "V", without: ["disk"] });
    expect(names(form)).toEqual(["filesystem", "windows_disk"]);
    await form.setProps({ without: ["windows_disk"] });
    expect(names(form)).toEqual(["disk", "filesystem"]);
    await form.findAll("textarea")[1]!.setValue("xfs");
    expect(now()).toEqual({ ...values, filesystem: "xfs" });

    const added = form.findAll("button").at(-1)!;
    await added.trigger("click");
    await form.setProps({ without: ["windows_disk"] });
    expect(names(form), "but not for the same ones once more").toEqual(["disk", "filesystem", ""]);
  });

  it("say when one is there twice, and follow what is said elsewhere", async () => {
    const { form } = keep(
      NamesAndValues,
      { a: "1", b: "2" },
      { label: "Variables", help: "What the answer file is told." },
    );
    expect(form.get(".form-text").text()).toBe("What the answer file is told.");
    await form.findAll("input")[1]!.setValue("a");
    expect(form.get(".invalid-feedback").text()).toBe("a is there twice, and the last one counts.");
    await form.setProps({ modelValue: { c: "3" } });
    expect(names(form)).toEqual(["c"]);
    expect(form.find(".invalid-feedback").exists()).toBe(false);
  });

  it("stay as they are being written when the same is read again", async () => {
    const { form } = keep(NamesAndValues, { b: "2", c: "3" }, { label: "Variables" });
    await form.findAll("button").at(-1)!.trigger("click");
    const added = form.findAll("input").at(-1)!.element;
    await form.setProps({ modelValue: { b: "2", c: "3" } });
    expect([names(form), document.activeElement === added]).toEqual([["b", "c", ""], true]);
    await form.findAll("input").at(-1)!.setValue("a");
    await form.setProps({ modelValue: { a: "", b: "2", c: "3" } });
    expect([names(form), document.activeElement === added], "in another order").toEqual([["b", "c", "a"], true]);
  });

  it("stay with whoever writes in them while others come and go", async () => {
    const { form } = keep(NamesAndValues, { a: "1", b: "2", c: "3" }, { label: "Variables" });
    await form.findAll("button").at(-1)!.trigger("click");
    const added = form.findAll("input").at(-1)!.element;
    await form.setProps({ modelValue: { b: "4", c: "3", d: "5" } });
    expect(names(form)).toEqual(["b", "c", "d", ""]);
    expect(form.findAll("textarea").map(({ element }) => element.value)).toEqual(["4", "3", "5", ""]);
    expect(document.activeElement).toBe(added);
  });

  it("are marked where the server found something wrong with one, and not where that is said elsewhere", async () => {
    const wrong = (form: VueWrapper): string[] =>
      form.findAll(".nb-pair").flatMap((pair) => {
        const marked = pair.findAll("[aria-invalid=true]").length;
        return marked ? [`${pair.get("input").element.value} ${marked}`] : [];
      });
    const values = { bcd: "/a b", "boot.wim": "/boot.wim", disk: "sda" };
    const { form } = keep(NamesAndValues, values, { label: "Files", without: ["disk"] });
    expect(wrong(form)).toEqual([]);
    await form.setProps({ wrong: "“/a b” has a space in it. Write %20 for one." });
    expect([wrong(form), form.get(".invalid-feedback").text()]).toEqual([
      ["bcd 2"],
      "“/a b” has a space in it. Write %20 for one.",
    ]);
    await form.setProps({ wrong: "boot.wim is there twice." });
    expect(wrong(form)).toEqual(["boot.wim 2"]);
    await form.setProps({ wrong: "disk is the name of a disk, such as /dev/sda." });
    expect([wrong(form), form.find(".invalid-feedback").exists()]).toEqual([[], false]);
  });
});

describe("the disk to install onto", () => {
  const chosen = (form: VueWrapper): string => form.get("select").element.selectedOptions[0]!.text;

  it("is looked for, or named", async () => {
    const { form, now } = keep(DiskField, { filesystem: "xfs" });
    expect(chosen(form)).toBe("Automatic");
    await form.get("select").setValue("nvme");
    expect(now()).toEqual({ filesystem: "xfs", disk_type: "nvme" });
    await form.get("select").setValue("named");
    expect(now()).toEqual({ filesystem: "xfs" });
    await form.get("input").setValue(" /dev/sdb ");
    expect(now()).toEqual({ filesystem: "xfs", disk: "/dev/sdb" });
    await form.get("input").setValue("");
    expect(form.find("input").exists()).toBe(true);
    await form.get("select").setValue("");
    expect(now()).toEqual({ filesystem: "xfs" });
    expect(form.find("input").exists()).toBe(false);
  });

  it("is left to what is above it, unless that is to be overruled", async () => {
    const { form, now } = keep(DiskField, {}, { above: "As its group says" });
    expect(chosen(form)).toBe("As its group says");
    await form.get("select").setValue("auto");
    expect(now()).toEqual({ disk_type: "auto" });
    expect(chosen(form)).toBe("Automatic");
  });

  it("goes by its number in Windows", async () => {
    const { form, now } = keep(DiskField, { disk_type: "auto" }, { windows: true });
    expect(chosen(form)).toBe("Automatic");
    expect(form.findAll("option").map((one) => one.text())).toEqual(["Automatic", "One I name"]);
    await form.get("select").setValue("named");
    await form.get("input").setValue("1");
    expect(now()).toEqual({ windows_disk: "1" });
  });

  it("is looked for where a kind is set that is not to be chosen here", () => {
    expect(chosen(keep(DiskField, { disk_type: "nvme" }, { windows: true }).form)).toBe("Automatic");
    expect(chosen(keep(DiskField, { disk_type: "floppy" }, { above: "As its group says" }).form)).toBe(
      "As its group says",
    );
  });

  it("says what is wrong with its name, and nothing of the other variables", async () => {
    const { form } = keep(DiskField, { disk: "sda" }, { wrong: "disk is the name of a disk, such as /dev/sda." });
    expect(form.get(".invalid-feedback").text()).toBe("This is the name of a disk, such as /dev/sda.");
    await form.setProps({ wrong: "filesystem has a line break in it." });
    expect(form.find(".invalid-feedback").exists()).toBe(false);
  });
});

it("a field for several lines has the same words around it as any other", async () => {
  const area = mount(AreaField, {
    props: { label: "Comment", modelValue: "Rack 1", wrong: "This is too long.", lines: true },
    attrs: { rows: 6, class: "g-col-6" },
  });
  const field = area.get("textarea");
  expect(area.get("label").attributes("for")).toBe(field.attributes("id"));
  expect(area.classes()).toContain("g-col-6");
  expect([field.attributes("rows"), field.attributes("wrap"), field.attributes("aria-invalid")]).toEqual([
    "6",
    "off",
    "true",
  ]);
  await field.setValue("Rack 2");
  await nextTick();
  expect(area.emitted("update:modelValue")).toEqual([["Rack 2"]]);
});
