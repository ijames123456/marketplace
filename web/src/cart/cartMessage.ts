// Turns whatever a cart call threw into Thai text.
import { maxLines } from "../api/cart";
import { ApiError } from "../api/client";
import { errorMessage } from "../shared/errorMessage";

/**
 * @param err - what a cart call threw
 * @returns the message to show
 */
export function cartMessage(err: unknown): string {
  // fetch rejects with a TypeError when the server cannot be reached at all.
  if (err instanceof TypeError) return "เชื่อมต่อเซิร์ฟเวอร์ไม่ได้";
  if (!(err instanceof ApiError)) return errorMessage(err);
  // Match the detail, not only 409: a conflict can have more than one cause.
  if (err.status === 409 && err.message === "not enough stock") return "สินค้าเหลือไม่พอ";
  if (err.status === 409 && err.message === "cart is full") return `ตะกร้าเต็มแล้ว (สูงสุด ${maxLines} รายการ)`;
  if (err.status === 401) return "เซสชันหมดอายุ โหลดหน้าใหม่แล้วเข้าสู่ระบบอีกครั้ง";
  if (err.status === 403) return "คำขอถูกปฏิเสธเพราะไม่ได้มาจากหน้าเว็บนี้ ลองโหลดหน้าใหม่";
  if (err.status === 404) return "ไม่พบสินค้านี้";
  if (err.status >= 500) return "ระบบขัดข้องชั่วคราว ลองใหม่อีกครั้ง";
  return `ส่งไม่สำเร็จ: ${err.message}`;
}
