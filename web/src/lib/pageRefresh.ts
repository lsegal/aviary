import { ref } from "vue";

/** Keys the routed page, so a new value mounts it afresh (#1821). */
export const pageKey = ref(0);

/** Remounts the routed page, which fetches its data again as it mounts. */
export function remountPage() {
	pageKey.value += 1;
}
