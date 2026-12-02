# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.60'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.60/aviary_v1.0.60_darwin_arm64.tar.gz'
      sha256 'ce500a53c49e5455cbf240a10f5fc5e7b12d0d7e296ced278850f125835321c3'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.60/aviary_v1.0.60_darwin_amd64.tar.gz'
      sha256 '7bd0d0619b2f042013edbae314f27de309a320b408e84a0cc94f7666100025dc'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.60/aviary_v1.0.60_linux_arm64.tar.gz'
      sha256 'de0def9787e52dc852ba6daf205b0bd58c41809314e4e61f152ba34e57c0d804'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.60/aviary_v1.0.60_linux_amd64.tar.gz'
      sha256 '19491734e8835d17460cddd3e6bf0fbec9049dd23e4d46c8e41ba0b98d8805e0'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
