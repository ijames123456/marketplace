const baht = new Intl.NumberFormat("th-TH", { style: "currency", currency: "THB" });

/**
 * Formats an amount for display in Thai baht.
 * The API sends satang; only the screen converts to baht.
 * @param satang - the amount in satang (1 baht = 100 satang)
 * @returns the amount as Thai currency text
 */
export const formatSatang = (satang: number) => baht.format(satang / 100);
