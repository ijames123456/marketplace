const baht = new Intl.NumberFormat("th-TH", { style: "currency", currency: "THB" });

// The API sends satang; only the screen converts to baht.
export const formatSatang = (satang: number) => baht.format(satang / 100);
