// The legacy build flag remains supported by the accepted isolated deployment.
export const enterpriseAccessLab = import.meta.env.VITE_ENTERPRISE_ACCESS_LAB === 'true'
export const enterpriseEnabled = import.meta.env.VITE_ENTERPRISE_ENABLED === 'true'
  || enterpriseAccessLab
