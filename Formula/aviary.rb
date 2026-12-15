# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.194'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.194/aviary_v1.0.194_darwin_arm64.tar.gz'
      sha256 '43c465173fa629563b31cb894ce4effe6ac3214c0fb23e87d9989049aff66bea'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.194/aviary_v1.0.194_darwin_amd64.tar.gz'
      sha256 '033b5b9c7d74cccebea17344af4297b405035024996b0a4df5eb6cdae6d20f21'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.194/aviary_v1.0.194_linux_arm64.tar.gz'
      sha256 '27343a032bd11f388a185250a2481b7e983e134ee272699be5c4742270e429a5'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.194/aviary_v1.0.194_linux_amd64.tar.gz'
      sha256 '46d7e5aa58559345e44f72ef25e77b9a91cf9549a1973d84f1d0184ac8fb7e7f'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
