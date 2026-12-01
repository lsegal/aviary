# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.55'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.55/aviary_v1.0.55_darwin_arm64.tar.gz'
      sha256 'ea8f952a7fc1a5c570acff6d8d5825b5955fec25a081f7267caba4d112ecfb35'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.55/aviary_v1.0.55_darwin_amd64.tar.gz'
      sha256 '0fedc9e7b9c935a98292a04b9152b9569be700de1c493ce3079fe47104441995'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.55/aviary_v1.0.55_linux_arm64.tar.gz'
      sha256 '87ca03ecbb1307a63f675587e4611a11305b65558f1ddfbb07a3bd7a1fe19177'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.55/aviary_v1.0.55_linux_amd64.tar.gz'
      sha256 'af5b04ad1737bd517728504d7abe547096286becab8d95c65b73d964b25b7efc'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
