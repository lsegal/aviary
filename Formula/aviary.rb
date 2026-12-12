# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.168'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.168/aviary_v1.0.168_darwin_arm64.tar.gz'
      sha256 '6fb084944627b6f1f600301eb5a2c7dfbe4282c1d0816a105db9a87d5396eea5'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.168/aviary_v1.0.168_darwin_amd64.tar.gz'
      sha256 '50ce92cc638c5a1f6144db806bfd1d00f8ce3801b138b807a1abe42dff104b4f'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.168/aviary_v1.0.168_linux_arm64.tar.gz'
      sha256 'e89252b44c1a31f04d978f3785d00d6cd098e931715265e24555d64a0eb13896'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.168/aviary_v1.0.168_linux_amd64.tar.gz'
      sha256 '62080f8e2780244058e565e0ccded3050739d461633559393436caf625b90ec5'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
