<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref } from "vue";
import { useRouter } from "vue-router";

import BaseChip from "@/components/BaseChip.vue";
import BaseField from "@/components/BaseField.vue";
import BaseMenu from "@/components/BaseMenu.vue";
import BaseNote from "@/components/BaseNote.vue";
import BaseTile from "@/components/BaseTile.vue";
import CardChoice from "@/components/CardChoice.vue";
import DraftForm from "@/components/DraftForm.vue";
import MenuItem from "@/components/MenuItem.vue";
import PageHero from "@/components/PageHero.vue";
import PersonPicture from "@/components/PersonPicture.vue";
import RoleChip from "@/components/RoleChip.vue";
import { useAction } from "@/composables/useAction";
import { useDraft } from "@/composables/useDraft";
import { useNow } from "@/composables/useNow";
import { RANKS, ROLES } from "@/content/roles";
import { SOURCES } from "@/content/sources";
import { changeUser, lockedUntil, type User } from "@/features/users/api";
import DeleteUser from "@/features/users/components/DeleteUser.vue";
import ResetPassword from "@/features/users/components/ResetPassword.vue";
import StopUser from "@/features/users/components/StopUser.vue";
import { useSessionStore } from "@/stores/session";
import { useToastsStore } from "@/stores/toasts";
import { ago, clock, shortDate } from "@/utils/time";
import { capital } from "@/utils/words";

const props = defineProps<{ user: User }>();
const emit = defineEmits<{ changed: [] }>();

const router = useRouter();
const session = useSessionStore();
const toasts = useToastsStore();
const now = useNow();

const local = computed(() => props.user.source === "local");
const oneself = computed(() => props.user.id === session.me?.id);
const locked = computed(() => lockedUntil(props.user, now.value));

const lastTime = computed(() => {
  if (oneself.value) return "now";
  return props.user.last_sign_in_at ? ago(new Date(props.user.last_sign_in_at), now.value) : "not yet";
});
const about = computed(() => {
  const who = [props.user.full_name, props.user.email].filter(Boolean).join(", ");
  const when = props.user.last_sign_in_at ? `Last signed in ${lastTime.value}.` : "Has not signed in yet.";
  return `${who && `${who}. `}${oneself.value ? "This is you." : when}`;
});

const saved = ({ role, full_name, email }: User): Pick<User, "role" | "full_name" | "email"> => ({
  role,
  full_name,
  email,
});
const form = useDraft(
  () => saved(props.user),
  async (changes) => {
    const user = await changeUser(props.user.id, changes);
    if (oneself.value) await session.again(); // what they may do, and what they are called, is all over the page
    emit("changed");
    return saved(user);
  },
);
const { draft, fields } = form;
const cards = RANKS.map((value) => ({ value, name: ROLES[value].name, says: ROLES[value].can }));

const asked = ref<"reset" | "stop" | "delete" | null>(null);

function deleted(): void {
  form.undo(); // there is nothing left to save it to
  void router.push({ name: "settings-users" });
}

const { run, busy, error } = useAction(async () => {
  await changeUser(props.user.id, { disabled: false });
  toasts.done(`${props.user.username} can sign in again.`, local.value ? "With the password they had." : undefined);
  emit("changed");
});
async function letThemIn(): Promise<void> {
  if (!(await run()) && error.value) toasts.failed("That did not work.", error.value);
}
</script>

<template>
  <PageHero :title="user.username">
    <template #picture><PersonPicture :role="user.role" :off="user.disabled" size="xl" /></template>
    <template #chip>
      <BaseChip v-if="user.disabled">Can’t sign in</BaseChip>
      <BaseChip v-else-if="locked" tone="warning" icon="lock-fill">Locked</BaseChip>
      <RoleChip v-else :role="user.role" />
    </template>
    {{ about }}
    <template #acts>
      <RouterLink v-if="oneself" class="btn btn-tile" :to="{ name: 'settings-account' }">Your profile</RouterLink>
      <template v-else>
        <button v-if="user.disabled" type="button" class="btn btn-primary" :disabled="busy" @click="letThemIn">
          Let them sign in again
        </button>
        <BaseMenu>
          <MenuItem v-if="local" icon="key" @click="asked = 'reset'">Reset their password…</MenuItem>
          <MenuItem v-if="!user.disabled" icon="slash-circle" @click="asked = 'stop'">Stop them signing in…</MenuItem>
          <hr v-if="local || !user.disabled" class="dropdown-divider" />
          <MenuItem icon="trash3" bad @click="asked = 'delete'">Delete…</MenuItem>
        </BaseMenu>
      </template>
    </template>
  </PageHero>
  <BaseNote v-if="locked && !user.disabled" tone="warning" icon="lock-fill">
    <template v-if="user.locked_from">
      Ten wrong passwords in a row from {{ user.locked_from }}. It opens there by itself at {{ clock(locked)
      }}{{ local ? ", or at once if you reset the password." : "." }}
    </template>
    <template v-else>
      Ten wrong passwords in a row, from where they have never signed in. Until {{ clock(locked) }} they can sign in
      only from where they have before{{ local ? ", or from anywhere if you reset the password." : "." }}
    </template>
    <template v-if="local" #end>
      <button type="button" class="btn btn-sm btn-tile" @click="asked = 'reset'">Reset it…</button>
    </template>
  </BaseNote>
  <BaseNote v-if="!user.role && !user.disabled" icon="info-circle">
    They are in none of the groups that have a role here, so they can’t sign in.
    <RouterLink class="nb-link" :to="{ name: 'settings-sign-in' }">Sign-in</RouterLink> says which groups do.
  </BaseNote>
  <DraftForm :of="form" :what="user.username">
    <div class="grid">
      <div class="nb-stack g-col-12 g-col-lg-7">
        <BaseTile title="What they can do">
          <CardChoice
            v-model="draft.role"
            label="Role"
            bare
            :cards="cards"
            :wrong="fields.role"
            :help="
              local ? '' : 'Set again from their groups each time they sign in, so a change here lasts until then.'
            "
          />
        </BaseTile>
        <BaseTile title="About them">
          <div class="nb-form nb-form-two">
            <BaseField v-model="draft.full_name" label="Full name" autocapitalize="words" :wrong="fields.full_name" />
            <BaseField v-model="draft.email" label="Email" type="email" :wrong="fields.email" />
          </div>
        </BaseTile>
      </div>
      <BaseTile title="How they sign in" class="g-col-12 g-col-lg-5 align-self-start">
        <dl class="nb-facts">
          <dt>With</dt>
          <dd>{{ capital(SOURCES[user.source]) }}</dd>
          <dt>Last time</dt>
          <dd>{{ capital(lastTime) }}</dd>
          <dt>Added</dt>
          <dd>{{ shortDate(new Date(user.created_at), now) }}</dd>
        </dl>
      </BaseTile>
    </div>
    <template #picture><PersonPicture :role="user.role" :off="user.disabled" size="lg" /></template>
  </DraftForm>
  <ResetPassword v-if="asked === 'reset'" :user="user" @close="asked = null" @reset="emit('changed')" />
  <StopUser v-else-if="asked === 'stop'" :user="user" @close="asked = null" @stopped="emit('changed')" />
  <DeleteUser v-else-if="asked === 'delete'" :user="user" @close="asked = null" @deleted="deleted" />
</template>
