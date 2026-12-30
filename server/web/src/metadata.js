// Fields that belong to one file and are never copied to the others.
export const own = ['Number', 'Title', 'PageCount', 'Volume']

export const shared = (fields) => Object.fromEntries(Object.entries(fields).filter(([k]) => !own.includes(k)))

// infoJobs turns the changed fields into jobs: the file itself gets all of them,
// its group, when chosen, only what the files have in common. Without that the
// others are left alone. force replaces a ComicInfo.xml that cannot be read.
export function infoJobs(path, changes, group, force) {
  const jobs = [{ paths: [path], fields: changes, force }]
  const rest = group.filter((p) => p !== path)
  if (rest.length && Object.keys(shared(changes)).length) jobs.unshift({ paths: rest, fields: shared(changes), force: false })
  return jobs
}
