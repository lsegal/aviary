// Calendar-day helpers for date-range pickers. Stores pick and chart days in
// the viewer's time zone and send the server RFC 3339 bounds, so a range is
// the viewer's days whatever zone the server is in (#2323, #2331).

const pad2 = (n: number) => String(n).padStart(2, "0");

/** A date's calendar day in the viewer's time zone, as YYYY-MM-DD. */
export function localDate(d: Date): string {
	return `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())}`;
}

/** Local midnight of a YYYY-MM-DD date, or null when it is not one. */
export function parseLocalDate(s: string): Date | null {
	const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(s);
	if (!m) return null;
	return new Date(Number(m[1]), Number(m[2]) - 1, Number(m[3]));
}

/** A time as RFC 3339 with the viewer's UTC offset. */
export function localRFC3339(d: Date): string {
	const off = -d.getTimezoneOffset();
	const sign = off < 0 ? "-" : "+";
	const abs = Math.abs(off);
	return `${localDate(d)}T${pad2(d.getHours())}:${pad2(d.getMinutes())}:${pad2(d.getSeconds())}${sign}${pad2(Math.floor(abs / 60))}:${pad2(abs % 60)}`;
}

/**
 * The [start, end) bounds of the local calendar days from start through
 * end, as RFC 3339, so the server reads the viewer's days rather than its
 * own or UTC ones. A value that is not a date passes through.
 */
export function localDayBounds(start: string, end: string) {
	const s = parseLocalDate(start);
	const e = parseLocalDate(end);
	if (e) e.setDate(e.getDate() + 1);
	return {
		start: s ? localRFC3339(s) : start,
		end: e ? localRFC3339(e) : end,
	};
}

/** The local calendar day `daysAgo` days before today. */
export function localDaysAgo(daysAgo: number): string {
	const d = new Date();
	d.setDate(d.getDate() - daysAgo);
	return localDate(d);
}

/**
 * The first day of a preset covering the last `days` calendar days
 * including today; 0 means today only.
 */
export function presetStart(days: number): string {
	return localDaysAgo(Math.max(days - 1, 0));
}

/** Every local calendar day from start through end, as YYYY-MM-DD. */
export function localDaysBetween(start: string, end: string): string[] {
	const cur = parseLocalDate(start);
	const last = parseLocalDate(end);
	if (!cur || !last) return [];
	const out: string[] = [];
	while (cur <= last) {
		out.push(localDate(cur));
		cur.setDate(cur.getDate() + 1);
	}
	return out;
}
