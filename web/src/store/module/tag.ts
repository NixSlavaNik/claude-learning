import { tagServiceClient } from "@/grpcweb";
import useCurrentUser from "@/hooks/useCurrentUser";
import { useMemoStore } from "@/store/v1";
import store, { useAppSelector } from "..";
import { deleteTag as deleteTagAction, renameTag as renameTagAction, setTags, upsertTag as upsertTagAction } from "../reducer/tag";

export const useTagStore = () => {
  const state = useAppSelector((state) => state.tag);
  const currentUser = useCurrentUser();

  const getState = () => {
    return store.getState().tag;
  };

  const fetchTags = async () => {
    const { tags } = await tagServiceClient.listTags({
      user: currentUser.name,
    });
    store.dispatch(setTags(tags.map((tag) => tag.name)));
  };

  const upsertTag = async (tagName: string) => {
    await tagServiceClient.upsertTag({
      name: tagName,
    });
    store.dispatch(upsertTagAction(tagName));
  };

  const deleteTag = async (tagName: string) => {
    await tagServiceClient.deleteTag({
      tag: {
        name: tagName,
        creator: currentUser.name,
      },
    });
    store.dispatch(deleteTagAction(tagName));
  };

  const renameTag = async (oldName: string, newName: string) => {
    await tagServiceClient.renameTag({ oldName, newName });
    store.dispatch(renameTagAction({ oldName, newName }));
    // Clear the memo cache so the home page re-fetches memo content with the
    // updated tag names.  fetchTags() is called last to update the tag sidebar.
    useMemoStore.getState().setState({ memoMapById: {} });
    await fetchTags();
  };

  return {
    state,
    getState,
    fetchTags,
    upsertTag,
    deleteTag,
    renameTag,
  };
};
