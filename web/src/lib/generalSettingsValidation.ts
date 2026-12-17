// Validation for the numeric fields on System → Settings → General. An empty
// field means "use the default"; anything else must be a value the server
// accepts, so invalid input is reported instead of saved as the default (#2915).

export interface GeneralFieldErrors {
	concurrency: string | null;
	serverPort: string | null;
	cdpPort: string | null;
}

// concurrencyError returns a message unless raw is empty, "auto", or a
// positive whole number.
export function concurrencyError(raw: string): string | null {
	const value = raw.trim();
	if (!value || value.toLowerCase() === "auto") return null;
	if (/^\d+$/.test(value) && Number(value) >= 1) return null;
	return `Concurrency must be "auto" or a whole number of at least 1, not "${value}".`;
}

// portError returns a message unless raw is empty or a port in 1–65535.
export function portError(label: string, raw: string): string | null {
	const value = raw.trim();
	if (!value) return null;
	const n = Number(value);
	if (/^\d+$/.test(value) && n >= 1 && n <= 65535) return null;
	return `${label} must be between 1 and 65535, not ${value}.`;
}

export function generalFieldErrors(inputs: {
	concurrency: string;
	serverPort: string;
	cdpPort: string;
}): GeneralFieldErrors {
	return {
		concurrency: concurrencyError(inputs.concurrency),
		serverPort: portError("Server port", inputs.serverPort),
		cdpPort: portError("CDP port", inputs.cdpPort),
	};
}

// firstGeneralFieldError returns the first error, in page order, or null.
export function firstGeneralFieldError(
	errors: GeneralFieldErrors,
): string | null {
	return errors.cdpPort ?? errors.concurrency ?? errors.serverPort;
}
