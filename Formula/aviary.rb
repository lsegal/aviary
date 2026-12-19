# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.233'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.233/aviary_v1.0.233_darwin_arm64.tar.gz'
      sha256 '75bee8bb90a4acd23cf1df6e327532af95a306ee216c6eda95e1718b8b52ae4e'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.233/aviary_v1.0.233_darwin_amd64.tar.gz'
      sha256 'd21fa58836bf8229d6f039f12ea04fd6546365bad75ca5aafa245304b84c97c9'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.233/aviary_v1.0.233_linux_arm64.tar.gz'
      sha256 'd06b712e557f668a52307a191f50151ba3bbd35a718626580455c9005a34f344'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.233/aviary_v1.0.233_linux_amd64.tar.gz'
      sha256 '80415f339b1478a2dc268ed5d4282eb615503e1298d2106f38c4cea39917de2d'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
