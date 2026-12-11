# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.157'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.157/aviary_v1.0.157_darwin_arm64.tar.gz'
      sha256 '24269c63129f9b0c21942f9d87fb9866cc8977d7d3aae2632653e2a89b4e3350'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.157/aviary_v1.0.157_darwin_amd64.tar.gz'
      sha256 'ce06fddc53759a3f261afbb1179c7505cd2ba246377385bcd1d624f78ec4a9e0'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.157/aviary_v1.0.157_linux_arm64.tar.gz'
      sha256 '3f7c991192cb7ea1ba21b53fe41b5fe1faadf7dc2cae1929b13f099412fc75b9'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.157/aviary_v1.0.157_linux_amd64.tar.gz'
      sha256 '63a64a8435d423b463d47e0825540724d28ec485ce370258ebde9ac475dd2f94'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
