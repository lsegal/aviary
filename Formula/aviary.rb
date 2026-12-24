# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.291'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.291/aviary_v1.0.291_darwin_arm64.tar.gz'
      sha256 '0352f24b0f3fea46be0773e791543b3556bfe7e1e8e6d6d427d948d58c0839ac'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.291/aviary_v1.0.291_darwin_amd64.tar.gz'
      sha256 'ff4db8f2d1b0a246feca8cefa3758d5ea37e7e6dca67d42050e6d1a75fb643ad'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.291/aviary_v1.0.291_linux_arm64.tar.gz'
      sha256 '40d6c55320c0c7181c0efd1b8997b2dd5e804a9bd68c4d24c168e81956330b2b'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.291/aviary_v1.0.291_linux_amd64.tar.gz'
      sha256 'dc8459bb42d9c01fe16a18943c5a1e8a1da098a6efa55974fccf8980dbf48743'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
