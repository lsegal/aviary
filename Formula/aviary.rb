# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.259'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.259/aviary_v1.0.259_darwin_arm64.tar.gz'
      sha256 '1aad07959fdb0724de0014a04015b7b1f3a65f2277d0b2342011b2bdfa57017a'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.259/aviary_v1.0.259_darwin_amd64.tar.gz'
      sha256 '271ea3f4b55edff927af0572089adfbd46c7e18130fe28b6d75e1c52db1c09d7'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.259/aviary_v1.0.259_linux_arm64.tar.gz'
      sha256 '6e08e5d7c2751fafd921e76d681948b92cc952febe6a3d9706b6e10757308bf4'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.259/aviary_v1.0.259_linux_amd64.tar.gz'
      sha256 '6ce2371055615a5ecbc1616daa380fc7e73e31071a31b402bc4ce5af523b01a7'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
