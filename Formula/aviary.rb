# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.143'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.143/aviary_v1.0.143_darwin_arm64.tar.gz'
      sha256 'a772e9064a697cb8667ca4d0299e845dadf9597c225bcd355bb2f58a8d5e736f'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.143/aviary_v1.0.143_darwin_amd64.tar.gz'
      sha256 '5e1516241fe9a2b21a2895353b695eb219a6833d303c9816275e51dcafeba146'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.143/aviary_v1.0.143_linux_arm64.tar.gz'
      sha256 'a4f99c1e2302faef27f41451b3baf2690669f072377f3fb59b484a9ef495e608'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.143/aviary_v1.0.143_linux_amd64.tar.gz'
      sha256 'e34ca35cfe89e9e589d0c94a3b308c2eb73613211dcdcbb7083543bc80e94dd4'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
