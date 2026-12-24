# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.276'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.276/aviary_v1.0.276_darwin_arm64.tar.gz'
      sha256 '96b1fe718ff2ecca2ce7768b766867701e072114f353c374be3752d0e80e23ac'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.276/aviary_v1.0.276_darwin_amd64.tar.gz'
      sha256 '0d3467243137a1f09157cabc970040a6ffd89242261953b9bde833d363c23c20'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.276/aviary_v1.0.276_linux_arm64.tar.gz'
      sha256 'ab70ec6aa86853dafeb07ea87193793c85d2072fdbbe8d69a60e606c8c0cf3f9'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.276/aviary_v1.0.276_linux_amd64.tar.gz'
      sha256 'a643f5163cc38169f748e9733edc8d27e62d5d5f10173c703eb1a09584183436'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
