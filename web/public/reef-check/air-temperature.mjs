export function airMetadata(value, reference = null, source = "unknown") {
  const number = value === "" || value == null ? null : Number(value)
  if (number === null) return {air_temperature_c:null, air_temperature_source:"unknown", air_temperature_reference:null}
  const automatic = source === "cwa_codis" && reference?.id && Number(reference.air_temperature_c) === number
  return {air_temperature_c:number, air_temperature_source:automatic ? "cwa_codis" : source === "unknown" ? "unknown" : "manual", air_temperature_reference:automatic ? reference : null}
}
export function airSourceText(metadata) {
  const value = metadata?.air_temperature_c
  if (value == null) return "氣溫未提供"
  const ref = metadata.air_temperature_reference
  if (metadata.air_temperature_source === "cwa_codis" && ref) {
    const time = value => value ? new Date(value).toLocaleString("zh-TW",{timeZone:"Asia/Taipei",hour12:false}).replaceAll("/",".") : "未記錄"
    return `氣溫 ${value} °C · 氣象署自動帶入 · ${ref.station_name} (${ref.station_id}) · 觀測：${time(ref.observed_at)} · 取得：${time(ref.fetched_at)}`
  }
  return `氣溫 ${value} °C · ${metadata.air_temperature_source === "manual" ? "手動填寫" : "來源未記錄"}`
}
