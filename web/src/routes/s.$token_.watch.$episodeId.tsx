import { createFileRoute } from '@tanstack/react-router';
import { $api } from '@/api/client';
import { idParam, searchOf, wholeNumber } from '@/lib/route-params';
import { SharedPlayerPage } from '@/features/anime/SharedPlayerPage';
import { AgeCheck, Unlock, Unusable } from '@/features/shares/SharePage';
import { useAdult } from '@/features/shares/adult';

// t: the second to start at, for a link to a moment.
const validateSearch = searchOf({ t: wholeNumber(0) });

export const Route = createFileRoute('/s/$token_/watch/$episodeId')({
  params: {
    parse: (p) => ({ token: p.token, episodeId: idParam(p.episodeId) }),
    stringify: (p) => ({ token: p.token, episodeId: String(p.episodeId) }),
  },
  validateSearch,
  component: function SharedWatch() {
    const { token, episodeId } = Route.useParams();
    const { t } = Route.useSearch();
    const share = $api.useQuery('get', '/s/{token}', { params: { path: { token } } });
    const [adult, confirmAdult] = useAdult(token);
    if (share.isPending) return null;
    if (share.isError || (!share.data.locked && !share.data.anime)) return <Unusable />;
    if (share.data.locked) return <Unlock token={token} />;
    if (share.data.r18 && !adult) return <AgeCheck onConfirm={confirmAdult} />;
    return <SharedPlayerPage token={token} work={share.data.anime!} episodeId={episodeId} startAt={t} />;
  },
});
