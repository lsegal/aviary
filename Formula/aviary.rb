# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.150'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.150/aviary_v1.0.150_darwin_arm64.tar.gz'
      sha256 '5bfe2641253493c430cf799c6c1d127cb5d79431fed3dd57f08d6bb53106c2ce'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.150/aviary_v1.0.150_darwin_amd64.tar.gz'
      sha256 '1fae6149e97d1c0d3a935e21298f9fc4b5715310907a43cc4c85e22cb0e7ca3e'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.150/aviary_v1.0.150_linux_arm64.tar.gz'
      sha256 '696b364af6f8e8ae458e375b9d0b0d36e3fa50a24bf88c41d76ba3d9925cbd81'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.150/aviary_v1.0.150_linux_amd64.tar.gz'
      sha256 '5e03047cdb2d008768bdbb3a044405dbb6d146a0269ecaad3d571c21fa837d79'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
