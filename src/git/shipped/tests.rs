use super::*;

/// Makes a hash of one repeated digit.
fn hash(digit: char) -> String {
    digit.to_string().repeat(40)
}

/// Makes a commit whose hash repeats `digit`.
fn commit(digit: char, message: &str) -> Commit {
    Commit {
        hash: hash(digit),
        authors: Vec::new(),
        topic: String::new(),
        message: message.into(),
        shipped_evidence: Vec::new(),
    }
}

/// Makes the evidence that points at the commit whose hash repeats `digit`.
fn by(method: EvidenceMethod, digit: char) -> ShippedEvidence {
    ShippedEvidence {
        method,
        hash: hash(digit),
    }
}

#[test]
fn every_commit_with_the_same_patch_names_the_others_in_range_order() {
    let range = ['a', 'b', 'c', 'd'].map(|digit| commit(digit, ""));
    let same_patches = [
        vec![hash('c'), hash('f'), hash('a'), hash('b')], // f is outside the range.
        vec![hash('d')],
    ];
    let expected = [('a', ['b', 'c']), ('b', ['a', 'c']), ('c', ['a', 'b'])].map(|(digit, others)| {
        (
            hash(digit),
            others.map(|other| by(EvidenceMethod::PatchId, other)).to_vec(),
        )
    });
    assert_eq!(evidence(&range, "", &[], &same_patches), BTreeMap::from(expected));
}

#[test]
fn a_reverted_change_that_came_back_did_not_ship_twice() {
    let range = [
        commit('a', "feat: A"),
        commit('b', &format!("This reverts commit {}.", hash('a'))),
        commit('c', &format!("This reverts commit {}.", hash('b'))),
    ];
    assert_eq!(
        evidence(&range, "", &[], &[vec![hash('a'), hash('c')]]),
        BTreeMap::new()
    );
}

#[test]
fn every_copy_on_the_shipped_ref_is_evidence() {
    let trailer = format!("(cherry picked from commit {})", hash('a'));
    let copies = [commit('e', &trailer), commit('f', &trailer)];
    let method = EvidenceMethod::ShippedRefTrailer {
        shipped_ref: "origin/main".into(),
    };
    let expected = vec![by(method.clone(), 'e'), by(method, 'f')];
    let found = evidence(&[commit('a', "fix: a")], "origin/main", &copies, &[]);
    assert_eq!(found, BTreeMap::from([(hash('a'), expected)]));
}

#[test]
fn a_trailer_that_names_a_commit_outside_the_range_links_nothing() {
    let range = [commit('a', &format!("(cherry picked from commit {})", hash('b')))];
    assert_eq!(evidence(&range, "", &[], &[]), BTreeMap::new());
}
