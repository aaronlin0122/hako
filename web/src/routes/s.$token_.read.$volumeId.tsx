import { createFileRoute } from '@tanstack/react-router';
import { idParam } from '@/lib/route-params';
import { SharedReaderPage } from '@/features/manga/reader/SharedReaderPage';
import { AgeCheck, Unlock, Unusable, useShare } from '@/features/shares/SharePage';
import { useAdult } from '@/features/shares/adult';

export const Route = createFileRoute('/s/$token_/read/$volumeId')({
  params: {
    parse: (p) => ({ token: p.token, volumeId: idParam(p.volumeId) }),
    stringify: (p) => ({ token: p.token, volumeId: String(p.volumeId) }),
  },
  component: function SharedRead() {
    const { token, volumeId } = Route.useParams();
    const share = useShare(token);
    const [adult, confirmAdult] = useAdult(token);
    if (share.gone) return <Unusable />;
    if (!share.data) return null;
    if (!share.data.locked && !share.data.manga) return <Unusable />;
    if (share.data.locked) return <Unlock token={token} />;
    if (share.data.r18 && !adult) return <AgeCheck onConfirm={confirmAdult} />;
    // A volume afresh each time: its page, its spreads.
    return <SharedReaderPage key={volumeId} token={token} volumeId={volumeId} />;
  },
});
