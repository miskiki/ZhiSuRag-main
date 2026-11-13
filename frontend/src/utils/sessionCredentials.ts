import { ref } from 'vue'

// Credentials are scoped to the current page. Browser persistence is
// provided exclusively by the server's HttpOnly refresh cookie.
export const accessToken = ref('')
export const fallbackRefreshToken = ref('')
