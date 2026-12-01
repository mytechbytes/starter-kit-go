// One's own picture.
import { type Profile, profileApi } from '@/api'
import { PictureField } from '@/components/app/picture-field'
import { useProfileSaved } from '@/features/account/fields'

export function PictureEditor({ profile }: { profile: Profile }) {
  const saved = useProfileSaved()
  return (
    <PictureField
      name={profile.user.name}
      url={profile.user.avatarUrl}
      kind="picture"
      upload={async (file) => saved(await profileApi.uploadPicture(file))}
      remove={async () => saved(await profileApi.removePicture())}
    />
  )
}
