// Open the row before using a secondary action. Its state survives refreshes.
exports.expandProfile = async (page, selector = '.currentProfile') => {
  const toggle = page.locator(selector + ' .profileToggle').first()
  await toggle.waitFor()
  if (await toggle.getAttribute('aria-expanded') !== 'true') await toggle.click()
}
